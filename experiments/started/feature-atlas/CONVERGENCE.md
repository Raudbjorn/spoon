# Do recurring edits implement the same capability?

**Keep matches as inspection leads.** This pilot found one relevant typed-array
pair, one boilerplate match and one missed Windows build pair. Inspect those
examples for complementary work, without automatically combining forks.

## Method and limits

Use the [range IDs](https://github.com/Raudbjorn/spoon/pull/170) and
[upstream contexts](https://github.com/Raudbjorn/spoon/pull/178). Compare
the eleven distinct retained fork pairs that share at least one reported
context. Exclude mirror 002, which has the same head as 001. Include two
controls selected separately from file and workflow inspection, outside the
anchor join. These pairs are within one upstream, with no shared ahead
commit or author under the pilot rule. Independence remains a proxy.

The [slicer](SLICER.md) groups each range. Join units by upstream path and
candidate declaration. Compare sets of changed identifier-like words carrying
their addition or deletion sign. Require two aligned terms, signed Jaccard
at least 0.20 and more aligned than reversed terms. Print both unit indices,
an anchor and the counts for each join. A pair qualifies if any unit pair
passes. Reject incomplete inputs. The thresholds are exploratory.

## Manual adjudication

A positive means the two forks address the same concrete capability, even
with different interfaces. I inspected the underlying edits to assign these
labels. The typed-array classification was refined after examining the
candidate. This is a diagnostic panel, not a blinded accuracy estimate.

| Range pairs | Evidence and decision |
| --- | --- |
| 004/010 | Positive, retrieved. Both preserve typed numeric column data through chunk processing. 004 adds explicit requests and null sentinels. 010 adds typed concatenation and numeric allocation. The lead is 004 unit 8 and 010 unit 7 at src/utils.js near flatten. The header alone does not identify the edited functions. |
| 406/411 | Positive, missed. Both add Windows CUDA 13.4 build workflows. Different new files have no upstream declaration. Their CPU flags and build targets differ. |
| 204/210 | Negative, retrieved. User events and deployment protection events share dispatch and test boilerplate. See units 2/1 at Event.ParsePayload and 4/3 at TestParseWebHook. |
| 001/003, 001/004, 001/006, 003/004, 003/006, 004/006 | Negative. Dictionary-page fetching, gzip decompression, typed outputs and promise rejection handling overlap in the reader but implement different changes. |
| 004/012, 008/012 | Negative. Typed output or query optimizations differ from statistics and regex matching. |
| 201/208 | Negative. Rate limiting and enterprise statistics both modify the client. |
| 207/213 | Negative control outside the join. LFS operations and repository enablement share request boilerplate. |

Fork-pair TP 1, FP 1, FN 1, TN 10. Precision and recall are both 1/2.
If typed-array handling requires identical null semantics, the positive
match disappears and both scores fall to zero. Opposite edits are exercised
by a synthetic reversal test. Other true positives outside the selected pairs
remain unknown. No evidence here supports suppressing forks or ranking ports.

## Repeat

Prepare the named public ranges as in the [replay instructions](SLICER.md).
Run `ATLAS_DIFFS="$root" go test -run 'TestDirectionAndAnchor|TestConvergencePilot' -count=1 -v .`
in this directory. No forge, model or sampled project code runs in the tests.
