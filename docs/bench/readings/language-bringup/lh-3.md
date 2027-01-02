# LH-3. Routing and attempt evidence

## What the observation establishes

The 2027-01-01 Codex CLI 0.180.0 observation saw nine selectors and 53
effort choices. The installed policy evaluated their explicit versioned
names with the worker role in isolated temporary state. The 2027-01-02
native selector list had the same set. Both lists describe availability.
The first policy replay allowed 41 pairs and declined 12.

| Worker class | Policy-eligible Codex IDs | Effort count |
|---|---|---|
| Fast | gpt-6-luna | 5 |
| Standard | gpt-6.1-terra | 6 |
| Deep | gpt-6-astra, gpt-6.1-sol, gpt-6.2-sol, gpt-6.2-astra, gpt-6.3-astra | 30 |

The fast row covers low, medium, high, xhigh and max. Each six-choice
row also includes ultra. The older Luna and base Sol missed the version
floor. The remaining refusal was persistent effort. A fresh host must
repeat discovery. Never substitute a family alias, convert an unknown
effort to a default or infer authorization from an installed executable.
The live route held because authorization and delivered quality were
unproven. The CLI shell-launch policy denied worker dispatch.

The separate Claude policy controls accepted versioned worker and critic
examples in fast, standard and deep classes. They refused a below-floor
version, an invalid dated selector and a family alias. These were
isolated policy inputs. No Claude CLI was run. No Claude or Gemini
model, account, effort or quota has live qualification from this trial.
No API request was sent.

## What was exercised

Run the offline tests in the [harness](../../../../calibration/oracles/lang-library/harness/README.md).
The focused routing group has 28 tests. In particular, test_ladder.py
runs five synthetic paths through observation, policy, quality, selection,
packet creation, usage and retry. Each accepts a transient retry on the same
pair, then escalates one tier after a second transient and again after a
failed gate. Each trace has four distinct tickets and 36 fixture tokens.
Synthetic API charges reach the four-cent test ceiling. These are inputs
to the accounting test, with no live cost or quality inference.

The two Kit CLI adapters received fake executables. The two API adapters
received in-memory HTTP responses. All four chose the expected request
fields and reported seven input and two output tokens per fixture. Both
CLI results lacked a served model ID, so they cannot settle an attempt.
Unknown usage, an unclear billing path, a mismatched effort and a stale
attempt all require reconciliation. A retry has a distinct ticket even
when the settings are identical.

A clean parent passed both CLI fixtures. Injecting a synthetic
`OPENAI_API_KEY` into their parent reached both fake endpoints, where
the test rejected it. An injected `ANTHROPIC_AUTH_TOKEN` reached the
fake Codex endpoint. Kit's named exclusions are insufficient for a
general subscription boundary. The standalone fixture now starts its
parent with only the reserved temporary directory, then adds its
private homes and synthetic exclusion probes. Both clients passed
all three parent environments. The endpoints still check for leaked
variables. Keep real dispatch disabled without an independently
isolated and verified account.

The reviewer path evaluates the selected session's exact offer, its
history and the producer against the pinned Kit catalog. An earlier
version could borrow an assessment for a different reviewer. Replaying
that failure now refuses the proposal. Same session, shared history,
same model, shared family or shared lineage do not supply independent
review. Independent review still requires the separate native oracle.

## Interfaces and limits

* The [Codex login path](https://developers.openai.com/codex/auth/) and
  [non-interactive mode](https://developers.openai.com/codex/noninteractive/)
  are distinct from the API route. A successful sign-in says nothing
  about the account actually used by a particular invocation.
* The [Claude CLI](https://code.claude.com/docs/en/cli-reference) and
  [model configuration](https://code.claude.com/docs/en/model-config)
  are checked separately from an API profile. Inspect the host's
  [authentication](https://code.claude.com/docs/en/authentication)
  and measured effort before dispatch.
* [Antigravity](https://antigravity.google/docs/cli/reference/) is proposed
  only through the local wrapper, with a matching group observation,
  both reserve windows and credit spillover disabled. The
  [Gemini CLI](https://geminicli.com/docs/cli/headless/) and
  [Gemini API](https://ai.google.dev/api/generate-content) use separate
  wire formats. The fixture rejects partial, denied or mismatched replies.
  No portable reasoning-effort mapping was assumed.
