package display

import (
	"crypto/aes"
	"crypto/subtle"
)

// OMAC1 (AES-CMAC, RFC 4493) : signature des requêtes Output Protection Manager.
func OMAC1(key, msg []byte) ([]byte, error) {
	c, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	const bs = 16
	l := make([]byte, bs)
	c.Encrypt(l, l)
	dbl := func(in []byte) []byte {
		out := make([]byte, bs)
		carry := in[0] >> 7
		for i := 0; i < bs-1; i++ {
			out[i] = in[i]<<1 | in[i+1]>>7
		}
		out[bs-1] = in[bs-1] << 1
		if carry == 1 {
			out[bs-1] ^= 0x87
		}
		return out
	}
	k1 := dbl(l)
	k2 := dbl(k1)
	n := (len(msg) + bs - 1) / bs
	complete := n > 0 && len(msg)%bs == 0
	if n == 0 {
		n = 1
	}
	last := make([]byte, bs)
	if complete {
		subtle.XORBytes(last, msg[(n-1)*bs:], k1)
	} else {
		rem := msg[(n-1)*bs:]
		copy(last, rem)
		last[len(rem)] = 0x80
		subtle.XORBytes(last, last, k2)
	}
	x := make([]byte, bs)
	for i := 0; i < n-1; i++ {
		subtle.XORBytes(x, x, msg[i*bs:(i+1)*bs])
		c.Encrypt(x, x)
	}
	subtle.XORBytes(x, x, last)
	c.Encrypt(x, x)
	return x, nil
}
