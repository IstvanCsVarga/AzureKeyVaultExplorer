# Security Policy

## Reporting a Vulnerability

**Do NOT open a public GitHub issue for security vulnerabilities.**

Strongroom interacts with Azure Key Vault, which stores sensitive secrets, keys, and certificates. We take security seriously. The [threat model](docs/threat-model.md) says what it protects against, how that is tested, and what it cannot do.

If you discover a security vulnerability, please report it privately, either [on GitHub](https://github.com/IstvanCsVarga/strongroom/security/advisories/new) or by email:

1. **Email**: istvan-csaba.varga@outlook.com
2. **Subject line**: `[SECURITY] Strongroom - <brief description>`
3. **Include**:
   - Description of the vulnerability
   - Steps to reproduce
   - Potential impact
   - Suggested fix (if any)

## Response Timeline

- **Acknowledgement**: Within 48 hours
- **Assessment**: Within 1 week
- **Fix**: Dependent on severity, but critical issues will be prioritized

## Scope

The following are in scope:

- Authentication bypass or credential exposure
- Unauthorized access to Key Vault secrets/keys/certificates
- Code injection via process execution (az CLI commands) or through text from a vault
- Changes in Azure that the user has not agreed to
- Dependency vulnerabilities with exploitable impact
- Sensitive data exposure in logs, crash dumps, or local storage

The following are out of scope:

- Issues requiring physical access to the user's machine, or malware that already runs there as the user
- Azure Key Vault service-level vulnerabilities (report to [Microsoft MSRC](https://msrc.microsoft.com))
- Social engineering attacks

## Supported Versions

Only the latest release is supported with security updates.

| Version | Supported |
|---------|-----------|
| Latest  | Yes       |
| Older   | No        |

## Security Best Practices for Users

- [Check your download](README.md#check-a-download) before you install it
- Use accounts with MFA, and keep the Azure CLI updated if you sign in through it (`az upgrade`)
- Don't run the app with elevated/root privileges
- Remove roles and firewall rules that you have added with the app when you no longer need them
