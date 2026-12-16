# Adversarial reviews

After each step, independent reviewers try to break the change. A finding counts only if a run proves it. Each entry records what was found and what happened to it.

## Step 4: vault discovery, items, errors (985a6c3)

Two reviewers, working separately. Together 19 findings, 7 of them reported by both. All were rerun before anything was changed.

**Intent.** The vault's token goes only to that vault. Names cannot point anywhere but to what they name. Secrets do not show in text, logs or errors. Each error has the right reason and a message fit to show. Everything Key Vault can hold can be opened. The fake behaves like Azure.

**Fixed**

| Finding | Severity | Fix |
|---|---|---|
| A list's link to its next page was followed to any Azure address with the vault's token, even to a secret's value | medium | Requests stay at the vault and on the list's path: `TestListsStayWhereTheyAre` |
| Redirects were followed, so asking for one secret could return another | medium | The HTTP client follows none: `TestRedirectsAreNotFollowed` |
| A secret printed in clear text from a struct's private field | medium | `Value` holds a function, which prints as an address: `TestValuesDoNotPrint` |
| An error quoted the secret if the answer was a success other than 200 | low | `TestErrorsDoNotQuoteTheSecret` |
| A vault in another tenant looked like an expired sign-in | medium | Own reason, with the vault's tenant: `TestSignInSolvesAProblem` |
| An untrusted certificate counted as "unreachable", and a proxy's web page as a decoding error | medium | New reason "intercepted": `TestInterceptedConnections` |
| A connection lost halfway counted as "other" | low | `TestExplainALostConnection` |
| Resource Graph's explanation was dropped | medium | `TestExplainResourceGraph` |
| Certificates with a secp256k1 key could not be opened | medium | Key Vault's own description is the fallback: `TestCertificateGoCannotRead` |
| Being asked to sign in again on a later page failed, because Key Vault's links name port 443 | low | `TestChallengeOnALaterPage` |
| HSM keys looked like software keys. Certificates did not show IP addresses. One documented firewall message was not understood. Two non-ASCII letters were accepted in vault names | low | `TestKeyTypes`, `TestCertificateNames`, `TestProblems`, `TestNamesAreChecked` |
| The fake could not open vaults with capitals, left out the port in links, crashed when a list got shorter, and opened disabled keys | low | `internal/fakeazure` |

While fixing this, the service turned out to remember only the last sign-in Azure had asked for, so a click in one tab could have answered another tab's request. Each problem now has its own.

**Dropped**

- *A certificate named "issuers" reads the vault's list of issuers.* The same vault, token and kind of request, and the answer cannot be read as a certificate, so nothing happens.
- *The SDK crashes if a vault's sign-in challenge names no tenant.* Key Vault always names one. Wails turns the crash into an error for that one call.
- *Certificates that are still being issued are not listed.* Deliberate: there is nothing in them to read yet.
