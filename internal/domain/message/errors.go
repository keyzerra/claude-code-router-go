package message

import "errors"

// Error validasi permintaan.
var (
	ErrMissingModel = errors.New("field model wajib diisi")
	ErrNoMessages   = errors.New("field messages tidak boleh kosong")
)
