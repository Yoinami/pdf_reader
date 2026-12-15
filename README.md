# pdfReader

Extract PDF text objects and horizontal or vertical vector strokes into rows. The Go package, Windows DLL and command-line tool share one extractor. PDFium runs locally through the embedded WebAssembly backend of go-pdfium.

## Quick start on Windows x64

From the project root, run these commands in PowerShell. The included two-page sample produces two text rows and six lines.

    .\dist\pdfReader.exe .\testdata\sample.pdf
    .\dist\pdfReader.exe -format csv -out rows.csv .\testdata\sample.pdf
    .\dist\pdfReader.exe -format json .\testdata\sample.pdf

Place options before the PDF path. Output defaults to stdout. The -out option creates a new file and refuses to overwrite an existing file. Errors go to stderr with a nonzero exit code. JSON output is an array. CSV uses UTF-8 and includes a header. For Japanese text in Excel, save with -format csv -out rows.csv. Files saved this way include a UTF-8 BOM. Standard output and the Go WriteCSV function omit the BOM. Use a terminal font with Japanese glyphs. For untrusted PDFs, import the text column as plain text in spreadsheets to prevent formula evaluation.

## Row contract

| Column | Meaning |
| --- | --- |
| page | One-based page number |
| type | text or line |
| text | Decoded text, empty for a line |
| minX | Left edge |
| maxX | Right edge |
| minY | Lower edge |
| maxY | Upper edge |
| fontSize | PDF text object's declared font size. Blank for lines in the table and CSV, omitted from JSON for lines |

Coordinates use PDF page user space, typically 72 units per inch, with positive Y pointing up. Page offsets are retained. Viewer rotation and zoom are not applied. Terminal coordinates display three decimal places. CSV and JSON preserve the extracted numeric precision.

Each page lists lines first in PDF object order. Text groups follow from top to bottom by descending maxY. Ties use ascending minX. Small differences in glyph height can affect ordering across columns on the same baseline.

Nearby horizontal text objects with the same font size are joined from left to right. A group uses the combined bounds of its members and preserves the source characters and spaces. The grouping uses visual spacing, so a Japanese phrase can occupy one row. Existing multi-character PDF objects stay intact.

The baseline tolerance is 15% of the scaled horizontal font size. Gaps larger than 60% of that size after the estimated character advance start a new group. A vertical table rule separates groups except for a tightly adjacent decimal point following a digit. Isolated characters, widely spaced headings and rotated text may remain separate. Pages with no matching objects contribute no rows.

Line bounds describe stroke centerlines. Equal Y values indicate a horizontal line and equal X values indicate a vertical line. Axis tolerance is 0.0001 user units. A stroked rectangle contributes four edges. A filled-only axis-aligned rectangle up to 2 units thick and at least five times as long as it is thick contributes one centerline. This heuristic can also capture decorative bars. Separate strokes are kept separate, including overlaps.

## Go integration

For a local consumer, run the following in its Go module, adjusting the checkout path.

    go mod edit -replace=pdfreader=../pdf_reader
    go get pdfreader

Import "pdfreader" and call the following inside a function returning error.

    rows, err := pdfreader.ReadFile("invoice.pdf")
    if err != nil {
        return err
    }
    for _, row := range rows {
        if row.FontSize != nil {
            fmt.Println(row.Page, row.Text, *row.FontSize)
        }
    }
    return nil

Use pdfreader.Extract(data) for a []byte input. Both entry points return ([]pdfreader.Row, error). WriteCSV and WriteTable take an io.Writer and the rows.

## DLL integration

Load dist/pdfReader.dll into a 64-bit Windows process. The generated dist/pdfReader.h declares the C ABI. No standalone PDFium installation is required.

    char *PdfRead(char *path);
    void PdfFree(char *result);

Pass a NUL-terminated UTF-8 path. The returned pointer owns a NUL-terminated UTF-8 JSON string. Success returns {"rows":[...]} and failure returns {"error":"..."}. Copy or parse the string before calling PdfFree exactly once, including on errors. Keep the DLL loaded for the lifetime of the process.

Example Python caller using only the standard library:

    import ctypes as c
    import json

    dll = c.CDLL("./dist/pdfReader.dll")
    dll.PdfRead.argtypes = [c.c_char_p]
    dll.PdfRead.restype = c.c_void_p
    dll.PdfFree.argtypes = [c.c_void_p]
    dll.PdfFree.restype = None

    ptr = dll.PdfRead("testdata/sample.pdf".encode("utf-8"))
    try:
        result = json.loads(c.string_at(ptr))
    finally:
        dll.PdfFree(ptr)
    if "error" in result:
        raise RuntimeError(result["error"])
    print(result["rows"])

## Build and verify

Use Go 1.27.5 or later with CGO enabled and a matching 64-bit GCC on PATH (tested with MSYS2 UCRT64). The first build needs access to the modules in go.mod.

    .\build.ps1

The script runs go test ./... and go vet ./... before building the DLL, C header and executable under dist. Generated files are ignored by Git. Run go fmt ./... after editing. The sample tests cover page numbering, transformed paths, closed rectangles, diagonal filtering, font sizes, CSV quoting, JSON omission and invalid input.

## Operational limits

- Text requires a decodable PDF text layer. Image-only scans need OCR. Password-protected documents requiring a password are unsupported.
- The extractor walks page objects and nested forms up to 64 levels. It skips images, annotations, other filled-only shapes, diagonal segments and curves. It does not determine visibility after clipping, masking or overpainting.
- The entire input and result are held in memory. A single shared worker serializes extraction with a 60-second queue timeout. This does not limit processing time. For untrusted documents, run the CLI in a separate process with appropriate time and memory limits.
- Review third-party license and notice requirements for Go dependencies and embedded PDFium before redistributing binaries.
