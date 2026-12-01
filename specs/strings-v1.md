# Goje string table, version 1

**Status:** Accepted for M32. See [RFC 0033](../rfcs/0033-m32-text-and-ui-layout.md).

A string table is one UTF-8 JSON document that maps keys to translated text for one or more locales. The game supplies it explicitly; the document cannot refer to a file or URL.

```json
{
  "version": 1,
  "default": "en",
  "locales": {
    "en": { "menu.resume": "Resume", "score": "Score: {0} of {1}" },
    "id": { "menu.resume": "Lanjutkan", "score": "Skor: {0} dari {1}" }
  }
}
```

- The JSON is at most 256 KiB including whitespace and must be valid UTF-8. The root is one object. Fields are case-sensitive and can appear in any order. Every field is required. Unknown, duplicate, and null fields are invalid. Trailing whitespace is allowed; extra values and other trailing data are not.
- `version` is the integer `1`; decimal and exponent spellings are invalid.
- `default` is the tag of a locale in `locales`.
- `locales` is an object of 1–16 locales in the order the game lists them. Each name is a locale tag, and duplicate tags are invalid.
- A locale tag is a language of 2–3 lowercase ASCII letters, optionally followed by `-` and one subtag of 2–8 lowercase ASCII letters or digits, such as `en`, `pt-br`, or `zh-hans`.
- Each locale is an object of 1–4096 entries. Each key is 1–64 bytes of lowercase ASCII letters, digits, `_`, and `.`, and duplicate keys in one locale are invalid. Each value is a string of at most 1024 bytes after JSON unescaping and contains no NUL character.
- In a value, `{0}` through `{9}` are placeholders, `{{` is a literal `{`, and `}}` is a literal `}`. Any other `{` or `}` is invalid, including `{x}` and `{10}`.

## Loading and ownership

`locale.Decode` takes one reader. It bounds the input stream, checks the whole document, and returns a nil `*Table` and an error on failure; it never returns a partial table. The caller owns opening and closing the input.

A `Table` is read-only after decoding and safe for concurrent use. `Table.Default` returns the default tag, `Table.Locales` returns a copy of the tags in file order, and `Table.Has` reports whether a tag is present.

`Table.Missing(tag)` returns the keys of the default locale that the locale lacks, in the default locale's file order, so a game or a test can check that a translation is complete. It does not fall back to a base language, and a tag the table lacks is missing every key.

## Lookup

`Table.Get(tag, key)` lowercases the requested tag and returns the first value it finds in this order:

1. The locale with that exact tag.
2. Its base language: the tag without the part from its last `-`, so `pt-br` falls back to `pt`.
3. The default locale.
4. The key itself, so a missing string is visible on screen instead of blank.

Get turns `{{` and `}}` into single braces. A value with placeholders comes back as its unexpanded template. Decoding prepares every value, so Get allocates nothing when the requested tag is already lowercase.

## Placeholders

`Table.Format(tag, key, args...)` looks up the value like Get and replaces each placeholder `{n}` with `args[n]`. A placeholder without a matching argument becomes empty text, and extra arguments are ignored. `{{` and `}}` become `{` and `}`. Placeholders can appear in any order and more than once, so a translation can reorder them.

## Not included

String tables hold text only. They have no plural rules, grammatical gender, number or date formatting, right-to-left layout, or shaping; the game chooses the right key and formats its arguments itself.

## Glyphs

The glyphs a locale needs must exist in the face the game draws with. The [built-in font](font-v1.md#built-in-font) covers ASCII only, so other scripts need a font sheet, and a game can pick a face per locale.
