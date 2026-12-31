# Register maps

The `*.json` files here are copied unchanged from
[bluetti-community/bluetti-registers](https://github.com/bluetti-community/bluetti-registers)
release `0.0.85` (commit `c9ece50fc29f575d5a13c723ab5d1be853d21181`):

- `ac200l.json` … `smeter.json` from `modbus-tcp/`

Their decoding was compared with bluetti-community/bluetti-modbus 0.83.0 (commit `f219f00`).

Do not edit them. To update, copy the files of a newer release, compare the decoding with
bluetti-community/bluetti-modbus built from that release, and record both versions here. A new or
renamed field changes what consumers of package `modbus` see, so an update goes through OpenSpec.

The corrections that the maps do not carry live in `../maps.go`, and each one names its source.

These files are distributed under the MIT License:

```
MIT License

Copyright (c) 2026 Patrick762

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
