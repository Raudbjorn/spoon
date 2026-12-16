package heat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

const maxTopicIDFBytes = 4 << 20

// LoadTopicIDFOverride loads the flag in preference to SPOON_TOPIC_IDF.
// A nil result selects the embedded corpus. A supplied file replaces it.
func LoadTopicIDFOverride(flagPath, envPath string) (TopicIDF, error) {
	path, source := flagPath, "--topic-idf"
	if path == "" {
		path, source = envPath, "SPOON_TOPIC_IDF"
	}
	if path == "" {
		return nil, nil
	}
	corpus, err := readTopicIDF(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	return corpus, nil
}

func readTopicIDF(path string) (TopicIDF, error) {
	// Reject named pipes before opening, then bound the read even if the file grows.
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular JSON file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxTopicIDFBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxTopicIDFBytes {
		return nil, fmt.Errorf("topic file exceeds %d bytes", maxTopicIDFBytes)
	}
	if !utf8.Valid(data) {
		return nil, errors.New("topic file must be UTF-8")
	}
	// Decode tokens so duplicate keys and null weights cannot silently become
	// a last-write-wins mapping or a zero-valued entry.
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, errors.New("expected a JSON object of topic weights")
	}
	corpus := make(TopicIDF)
	for decoder.More() {
		key, err := decoder.Token()
		topic, ok := key.(string)
		if err != nil || !ok || topic == "" || strings.TrimSpace(topic) != topic {
			return nil, errors.New("expected a nonempty topic without surrounding whitespace")
		}
		if _, seen := corpus[topic]; seen {
			return nil, errors.New("duplicate topic in corpus")
		}
		token, err := decoder.Token()
		weight, ok := token.(float64)
		if err != nil || !ok || weight < 0 {
			return nil, errors.New("expected a nonnegative numeric topic weight")
		}
		corpus[topic] = weight
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') || len(corpus) == 0 {
		return nil, errors.New("expected a complete, nonempty topic object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after topic object")
	}
	return corpus, nil
}
