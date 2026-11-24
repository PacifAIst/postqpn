PostQPN README, section "Licence" (as published at
https://github.com/PacifAIst/postqpn on 2026-11-24)

PostQPN is licensed under the GNU Affero General Public License v3.0 only
(LICENSE). Every source file carries
"SPDX-License-Identifier: AGPL-3.0-only".

Wintun linking exception (draft, pending legal review). The full Windows
tunnel needs wintun.dll, a driver library from WireGuard LLC. Wintun's own
licence allows shipping the unmodified DLL with programs that use it through
its published API, as PostQPN does, and asks nothing of PostQPN's licence.
The exception exists because of the AGPL's own rules: they would require the
DLL's source under AGPL-compatible terms for anyone who passes on the
Windows package, and Wintun's terms (source under GPL-2.0, binaries not
modifiable) cannot meet that. The end of LICENSE therefore adds a narrow AGPL
section 7 permission: you may convey PostQPN combined with that one,
unmodified library. It covers no other library, and all PostQPN code stays
AGPL-3.0-only. The Linux, macOS and Microsoft Store builds do not use Wintun.

Contributions require a Contributor License Agreement; see CONTRIBUTING.md.

CONTRIBUTING.md currently opens with this notice:

  PostQPN uses a CLA. The CLA text is pending legal review and is not yet
  in effect. Please do not submit pull requests or patches until this
  notice is replaced. Issues and security reports are welcome.
