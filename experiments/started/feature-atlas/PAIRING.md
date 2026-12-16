# Can one fork supply tests for another?

**Keep automatic composition parked.** The [convergence pilot](CONVERGENCE.md)
found one related typed-array pair and a Windows CUDA pair missed by the join.
That justified inspecting a test port, differing implementations and a control.
The examples below are static review leads. No sampled code ran.

## Evidence

IDs resolve to public fork, upstream base and fork head in the
[pinned manifest](https://github.com/Raudbjorn/spoon/pull/170). Each trial
checked the donor's base-to-head patch against both the receiver's own base
and its head, in separate temporary Git indexes. The projects use different
base revisions. A failure at both points cannot be attributed to the
receiver's changes alone.

| Donor to receiver | Selected paths | Receiver base | Receiver head |
| --- | --- | --- | --- |
| 004 to 010 | test/read.typed.test.js | applies | applies |
| 010 to 004 | Entire patch | fails | fails |
| 406 to 411 | Entire patch | applies | applies |
| 210 to 204 | github/messages_test.go | fails | fails |
| 006 to 003 | test/read.test.js | fails | fails |

- **004 to 010 provides a counterexample to a clean textual port implying a usable test.**
  The new test never overlaps the receiver's changed paths. It expects
  per-column typed array requests and null sentinels. Searching for
  `typedArrayRequests` or `nullSentinel` in the read path, type declarations,
  row group and utility files gives 15 matching lines at 004's head and
  zero at 010's. Range 010 optimizes concatenation of typed chunks. It
  supplies no evidence of satisfying that option contract. Adapt the test
  to assert constructor and value preservation separately from null handling.
  No failing test execution is inferred.
- **010 to 004** could complement the conversion path with a typed
  concatenation fast path. The full patch also edits documentation and
  fails even on the receiver base. Review null handling and constructors
  before isolating the relevant helper.
- **406 to 411** adds a separate Windows CUDA workflow. Both package
  builds, with different target and CPU options. Check artifact names,
  toolchain requirements and processor compatibility before combining
  jobs. The successful check says nothing about builds or deployment.
- **210 to 204** concerns deployment protection events versus user events.
  Shared webhook test plumbing does not make the payloads interchangeable.
  **006 to 003** tests promise rejection handling versus gzip decompression.
  The reader could benefit from both, but the test needs the error-handling
  path. Neither selected test patch applies directly.

## Reproduce without checking out or executing fork code

Prepare the [public repositories](https://github.com/Raudbjorn/spoon/pull/170)
with the changed blobs and receiver tree objects present. For a row, set
`donor` and `receiver` to the two bare repository directories, set
`base` and `head` to the donor revisions and `target` to the receiver
base or head. Set `include` to the literal path in the table or a literal
asterisk for an entire patch.

```bash
set -eu
tmp=$(mktemp -d)
trap 'rm -f "$tmp/index" "$tmp/patch" && rmdir "$tmp"' EXIT
git --no-lazy-fetch -C "$donor" diff --no-ext-diff --no-textconv --no-renames \
  --default-prefix --no-color --inter-hunk-context=0 -U3 -O/dev/null \
  --diff-algorithm=myers "$base" "$head" > "$tmp/patch"
export GIT_INDEX_FILE="$tmp/index"
git --no-lazy-fetch -C "$receiver" read-tree "$target"
git --no-lazy-fetch -C "$receiver" apply --cached --check --include="$include" "$tmp/patch"
```

Check that the path filter selects a real change before interpreting success.
Treat missing objects or unavailable history as unknown. With the named
source files available, repeat this query at each typed-array head.

```sh
git --no-lazy-fetch -C "$receiver" grep -c -e typedArrayRequests -e nullSentinel \
  "$target" -- src/read.js src/types.d.ts src/rowgroup.js src/utils.js
```

All build, runtime and test outcomes remain unknown. The small, purposive
sample gives no estimate of how often a port will succeed.
