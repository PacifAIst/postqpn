PostQPN README, section "Licence" (as published at
https://github.com/PacifAIst/postqpn on 2026-11-24)

PostQPN is licensed under the GNU Affero General Public License v3.0 only
(LICENSE). Every source file carries
"SPDX-License-Identifier: AGPL-3.0-only".

Wintun linking exception (draft, pending legal review). The full Windows
tunnel needs wintun.dll, a driver library from WireGuard LLC whose licence is
not AGPL-compatible. The end of LICENSE adds a narrow AGPL section 7
permission: you may convey PostQPN combined with that one, unmodified
library. It covers no other library, and all PostQPN code stays
AGPL-3.0-only. The Linux, macOS and Microsoft Store builds do not use Wintun.

Contributions require a Contributor License Agreement; see CONTRIBUTING.md.

CONTRIBUTING.md currently opens with this notice:

  PostQPN uses a CLA. The CLA text is pending legal review and is not yet
  in effect. Please do not submit pull requests or patches until this
  notice is replaced. Issues and security reports are welcome.
