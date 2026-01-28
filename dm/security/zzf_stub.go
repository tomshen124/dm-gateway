//go:build !cgo || !linux
// +build !cgo,!linux

package security

import "unsafe"

// Stub implementations for CGO functions when CGO is disabled
func initThirdPartCipher(cipherPath string) error {
	// Return nil to allow initialization without third party cipher
	return nil
}

func cipherGetCount() int {
	return 0
}

func cipherGetInfo(index, cipher_id, strptr, ty, blk_size, kh_size uintptr) {
	// No-op stub
}

func cipherEncryptInit(encryptType, keyPtr, keyLen, tmp_para uintptr) {
	// No-op stub
}

func cipherGetCipherTextSize(encryptType, tmp_para, plainLen uintptr) uintptr {
	return plainLen
}

func cipherEncrypt(encryptType, tmp_para, plainPtr, plainLen, cipherPtr, cipherLen uintptr) uintptr {
	// Copy plain text to cipher text as fallback
	if plainLen > 0 && cipherLen > 0 {
		src := (*[1 << 30]byte)(unsafe.Pointer(plainPtr))[:plainLen:plainLen]
		dst := (*[1 << 30]byte)(unsafe.Pointer(cipherPtr))[:cipherLen:cipherLen]
		copy(dst, src)
	}
	return plainLen
}

func cipherDecryptInit(encryptType, keyPtr, keyLen, tmp_para uintptr) {
	// No-op stub
}

func cipherDecrypt(encryptType, tmp_para, cipherPtr, cipherLen, plainPtr, plainLen uintptr) uintptr {
	// Copy cipher text to plain text as fallback
	if cipherLen > 0 && plainLen > 0 {
		src := (*[1 << 30]byte)(unsafe.Pointer(cipherPtr))[:cipherLen:cipherLen]
		dst := (*[1 << 30]byte)(unsafe.Pointer(plainPtr))[:plainLen:plainLen]
		copy(dst, src)
	}
	return cipherLen
}

func cipherClean(encryptType, tmp_para uintptr) {
	// No-op stub
}
