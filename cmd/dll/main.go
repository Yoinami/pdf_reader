package main

/*
#include <stdlib.h>
*/
import "C"
import (
	"encoding/json"
	"pdfreader"
	"unsafe"
)

// PdfRead returns an owned UTF-8 JSON result. Release it with PdfFree.
//
//export PdfRead
func PdfRead(path *C.char) (out *C.char) {
	defer func() {
		if recover() != nil {
			out = C.CString(`{"error":"internal PDF extraction failure"}`)
		}
	}()
	if path == nil {
		return C.CString(`{"error":"missing path"}`)
	}
	rows, err := pdfreader.ReadFile(C.GoString(path))
	if err == nil {
		var data []byte
		data, err = json.Marshal(map[string]any{"rows": rows})
		if err == nil {
			return C.CString(string(data))
		}
	}
	data, _ := json.Marshal(map[string]string{"error": err.Error()})
	return C.CString(string(data))
}

// PdfFree releases a result returned by PdfRead.
//
//export PdfFree
func PdfFree(result *C.char) { C.free(unsafe.Pointer(result)) }
func main()                  {}
