package crypto

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

var errBad = errors.New("密文和当前的 FIELD_ENCRYPTION_KEY 对不上")

func splitKey(fieldKey string) ([]byte, []byte, error) {
	if fieldKey == "" {
		return nil, nil, errors.New("FIELD_ENCRYPTION_KEY 是空的")
	}
	sum := sha256.Sum256([]byte(fieldKey))
	return sum[:16], sum[16:], nil
}

func pkcs7Pad(b []byte, block int) []byte {
	n := block - len(b)%block
	out := make([]byte, len(b)+n)
	copy(out, b)
	for i := len(b); i < len(out); i++ {
		out[i] = byte(n)
	}
	return out
}

func pkcs7Unpad(b []byte, block int) ([]byte, error) {
	if len(b) == 0 || len(b)%block != 0 {
		return nil, errBad
	}
	n := int(b[len(b)-1])
	if n == 0 || n > block || n > len(b) {
		return nil, errBad
	}
	for _, c := range b[len(b)-n:] {
		if int(c) != n {
			return nil, errBad
		}
	}
	return b[:len(b)-n], nil
}

func Encrypt(fieldKey, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	signing, enc, err := splitKey(fieldKey)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return "", err
	}
	padded := pkcs7Pad([]byte(plaintext), aes.BlockSize)
	buf := make([]byte, 25+len(padded))
	buf[0] = 0x80
	binary.BigEndian.PutUint64(buf[1:9], uint64(time.Now().Unix()))
	if _, err := rand.Read(buf[9:25]); err != nil {
		return "", err
	}
	cipher.NewCBCEncrypter(block, buf[9:25]).CryptBlocks(buf[25:], padded)
	mac := hmac.New(sha256.New, signing)
	_, _ = mac.Write(buf)
	return base64.URLEncoding.EncodeToString(append(buf, mac.Sum(nil)...)), nil
}

func Decrypt(fieldKey, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	signing, enc, err := splitKey(fieldKey)
	if err != nil {
		return "", err
	}
	raw, err := base64.URLEncoding.DecodeString(token)
	if err != nil || len(raw) < 25+aes.BlockSize+sha256.Size || raw[0] != 0x80 {
		return "", errBad
	}
	macStart := len(raw) - sha256.Size
	mac := hmac.New(sha256.New, signing)
	_, _ = mac.Write(raw[:macStart])
	if subtle.ConstantTimeCompare(mac.Sum(nil), raw[macStart:]) != 1 || (macStart-25)%aes.BlockSize != 0 {
		return "", errBad
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return "", err
	}
	plain := make([]byte, macStart-25)
	cipher.NewCBCDecrypter(block, raw[9:25]).CryptBlocks(plain, raw[25:macStart])
	plain, err = pkcs7Unpad(plain, aes.BlockSize)
	return string(plain), err
}

func EncryptFile(ctx context.Context, key, source, target string) error {
	if key == "" {
		return errors.New("没有设置 BACKUP_ENCRYPTION_KEY，不能上传未加密的备份。")
	}
	signing, enc, err := splitKey(key)
	if err != nil {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if info, err := in.Stat(); err != nil {
		return err
	} else if !info.Mode().IsRegular() {
		return errors.New("备份源不是普通文件。")
	}
	stage, err := os.CreateTemp(filepath.Dir(target), ".encrypted-*")
	if err != nil {
		return err
	}
	name := stage.Name()
	defer os.Remove(name)
	defer stage.Close()
	if err := stage.Chmod(0600); err != nil {
		return err
	}
	encoder, mac := base64.NewEncoder(base64.URLEncoding, stage), hmac.New(sha256.New, signing)
	w := io.MultiWriter(encoder, mac)
	hdr := make([]byte, 25)
	hdr[0] = 0x80
	binary.BigEndian.PutUint64(hdr[1:9], uint64(time.Now().Unix()))
	if _, err := rand.Read(hdr[9:]); err != nil {
		return err
	}
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return err
	}
	cbc, buf := cipher.NewCBCEncrypter(block, hdr[9:]), make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := io.ReadFull(in, buf)
		if rerr != nil && rerr != io.EOF && rerr != io.ErrUnexpectedEOF {
			return rerr
		}
		if rerr == nil {
			cbc.CryptBlocks(buf, buf)
			if _, err := w.Write(buf); err != nil {
				return err
			}
			continue
		}
		pad := pkcs7Pad(buf[:n], aes.BlockSize)
		cbc.CryptBlocks(pad, pad)
		if _, err := w.Write(pad); err != nil {
			return err
		}
		break
	}
	if _, err := encoder.Write(mac.Sum(nil)); err != nil {
		return err
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	if err := stage.Sync(); err != nil {
		return err
	}
	if err := stage.Close(); err != nil {
		return err
	}
	return os.Rename(name, target)
}

func DecryptFile(ctx context.Context, key, source, target string) error {
	if key == "" {
		return errors.New("没有设置 BACKUP_ENCRYPTION_KEY，无法解密备份。")
	}
	signing, enc, err := splitKey(key)
	if err != nil {
		return err
	}
	tok, err := os.Open(source)
	if err != nil {
		return err
	}
	defer tok.Close()
	raw, err := os.CreateTemp(filepath.Dir(target), ".fernet-ciphertext-*")
	if err != nil {
		return err
	}
	defer os.Remove(raw.Name())
	defer raw.Close()
	if err := raw.Chmod(0600); err != nil {
		return err
	}
	rd, buf := base64.NewDecoder(base64.URLEncoding, tok), make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := rd.Read(buf)
		if n > 0 {
			if _, err := raw.Write(buf[:n]); err != nil {
				return err
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return errBad
		}
	}
	size, err := raw.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if size < 73 || (size-25-sha256.Size)%aes.BlockSize != 0 {
		return errBad
	}
	if _, err := raw.Seek(0, io.SeekStart); err != nil {
		return err
	}
	mac := hmac.New(sha256.New, signing)
	sig := make([]byte, sha256.Size)
	if _, err := io.CopyN(mac, raw, size-sha256.Size); err != nil {
		return errBad
	}
	if _, err := io.ReadFull(raw, sig); err != nil || subtle.ConstantTimeCompare(mac.Sum(nil), sig) != 1 {
		return errBad
	}
	if _, err := raw.Seek(0, io.SeekStart); err != nil {
		return err
	}
	hdr := make([]byte, 25)
	if _, err := io.ReadFull(raw, hdr); err != nil || hdr[0] != 0x80 {
		return errBad
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return err
	}
	cbc := cipher.NewCBCDecrypter(block, hdr[9:])
	plain, err := os.CreateTemp(filepath.Dir(target), ".decrypted-*")
	if err != nil {
		return err
	}
	name := plain.Name()
	defer os.Remove(name)
	defer plain.Close()
	if err := plain.Chmod(0600); err != nil {
		return err
	}
	for rem := size - 25 - sha256.Size; rem > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		cnt := min(int64(len(buf)), rem)
		chunk := buf[:int(cnt)]
		if _, err := io.ReadFull(raw, chunk); err != nil {
			return errBad
		}
		cbc.CryptBlocks(chunk, chunk)
		rem -= cnt
		if rem == 0 {
			if chunk, err = pkcs7Unpad(chunk, aes.BlockSize); err != nil {
				return errBad
			}
		}
		if _, err := plain.Write(chunk); err != nil {
			return err
		}
	}
	if err := plain.Sync(); err != nil {
		return err
	}
	if err := plain.Close(); err != nil {
		return err
	}
	return os.Rename(name, target)
}
