# Upstream issues addressed in this fork

This fork is based on [d3vilh/openvpn-ui](https://github.com/d3vilh/openvpn-ui) `0.9.5.6`. This page tracks which upstream issues
the fork fixes. A fix here is **not** an upstream fix: the upstream project has not merged these changes. Each issue is only
referenced; this fork does not close or modify anything in the upstream repository.

| Upstream issue | Problem | Status in this fork | Fixed in |
|----------------|---------|---------------------|----------|
| [#96](https://github.com/d3vilh/openvpn-ui/issues/96) | Certificate name format: details popup did not open for names with a period | Fixed | [v1.1.0](https://github.com/dubey-omprakash/openvpn-ui/releases/tag/v1.1.0) (first in 1.0.0) |
| [#97](https://github.com/d3vilh/openvpn-ui/issues/97) | Renew / Revoke / Delete gave 404 for names with a period or old `index.txt` entries | Fixed | [v1.1.0](https://github.com/dubey-omprakash/openvpn-ui/releases/tag/v1.1.0) (first in 1.0.0) |
| [#158](https://github.com/d3vilh/openvpn-ui/issues/158) | `custom.js` loaded before jQuery | Fixed | [v1.2.1](https://github.com/dubey-omprakash/openvpn-ui/releases/tag/v1.2.1) (first in 1.1.1) |
| [#167](https://github.com/d3vilh/openvpn-ui/issues/167) | `.ovpn` always embedded `ta.key` even without tls-crypt | Fixed | [v1.2.1](https://github.com/dubey-omprakash/openvpn-ui/releases/tag/v1.2.1) (first in 1.1.1) |
| [#146](https://github.com/d3vilh/openvpn-ui/issues/146) | Revoked certificates can connect again after the CRL is regenerated | **Not fixed** (cause is in the server image's `rmcert.sh`, see below) | – |
| [#154](https://github.com/d3vilh/openvpn-ui/issues/154), [#159](https://github.com/d3vilh/openvpn-ui/issues/159), [#163](https://github.com/d3vilh/openvpn-ui/issues/163) | Server-image and other issues | Not addressed | – |

Issue [#160](https://github.com/d3vilh/openvpn-ui/issues/160) is not recorded here: add a row once its fix is confirmed against the code.

**About #146.** *Delete* removes the certificate's line from EasyRSA's `index.txt`; the next CRL regeneration then no longer lists
that serial as revoked, so an old client with that certificate can connect again. Revoking is safe; avoid *Delete* on a revoked
certificate until the server image keeps revoked entries.

## Optional: leave a comment on the upstream issue

Anyone with a GitHub account can add a comment so other users find the fix. Keep it short and factual; do not close the issue
(that is the maintainer's decision). Suggested texts:

**#96 and #97**
> I hit this too and fixed it in a personal fork (not an official release): the details modal id is sanitised (`safeid`) and the
> Renew/Revoke/Delete links fall back to the CN / `none` / `dynamic.pool` when an `index.txt` field is empty, so names like
> `first.last` work. Code and changelog: https://github.com/dubey-omprakash/openvpn-ui/releases/tag/v1.1.0 . Happy to turn it into
> a pull request if useful.

**#158**
> In my fork the `custom.js` script tag was removed from the header (it stays in the footer, after jQuery):
> https://github.com/dubey-omprakash/openvpn-ui/releases/tag/v1.2.1 . This removes the "$ is not defined" error. I can send it as a PR.

**#167**
> Fix in my fork: the `<tls-crypt>` block is added to the generated `.ovpn` only when the server config has `tls-crypt` enabled
> (`conf/openvpn-client-config.tpl` and `saveClientConfig`): https://github.com/dubey-omprakash/openvpn-ui/releases/tag/v1.2.1 .
> I can send it as a PR.
