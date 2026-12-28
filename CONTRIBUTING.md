# Contributing to Hextlers

1. Open an issue that describes what a player or extension creator would notice.
2. For a gameplay rule, follow [the rule contract](docs/decisions.md#rule-contract). Change the specification, Starlark policy, Lean model and tests together.
3. Official packs are edited in their own repositories. See [extensions](docs/extensions.md).
4. Run `scripts/check.sh` before you open a pull request. It needs Go 1.27.3, Lean 4.36.0, Python 3 and [Specs Core CLI 0.68.1](https://github.com/specscore/specscore-cli/releases/tag/v0.68.1).

Contribute only work you can license under the [project licence](LICENSE), and name any third-party source. Use original names and art. Outside pull requests cannot be merged until a contributor agreement is in place.

Lean and Starlark files are code. Do not run ones you do not trust on a computer that holds your credentials.

Report security problems privately through the repository's Security tab.
