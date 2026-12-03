package totp

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// StepMillis 是一个 TOTP 时间步的毫秒数。
const StepMillis = 30000

// Digits 是验证码的十进制位数。
const Digits = 6

// symbols 把大写后的 ASCII 字符映射为 Base32 符号值，-1 表示未知字符。
var symbols = func() [128]int8 {
	var table [128]int8
	for i := range table {
		table[i] = -1
	}
	for i, c := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567" {
		table[c] = int8(i)
	}
	table['0'] = table['O']
	table['1'] = table['I']
	return table
}()

// decoder 是逐个 5 位符号累积字节的 Base32 解码状态。
type decoder struct {
	buf   []byte
	shift int
	carry byte
}

// write 把一个 5 位符号写入解码状态。
func (d *decoder) write(symbol byte) {
	d.shift -= 5
	switch {
	case d.shift > 0:
		d.carry |= symbol << d.shift
	case d.shift < 0:
		d.buf = append(d.buf, d.carry|symbol>>-d.shift)
		d.shift += 8
		d.carry = symbol << d.shift
	default:
		d.buf = append(d.buf, d.carry|symbol)
		d.shift = 8
		d.carry = 0
	}
}

// Decode 按 base32.js 的宽松规则把 secret 解码为 HMAC 密钥。
func Decode(secret string) []byte {
	d := decoder{buf: make([]byte, 0, len(secret)*5/8+1), shift: 8}
	for _, r := range secret {
		if r >= utf8.RuneSelf {
			units := utf16.RuneLen(r)
			if units < 1 {
				units = 1
			}
			for range units {
				d.write(0)
			}
			continue
		}
		c := byte(r)
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c == '=' {
			continue
		}
		symbol := byte(0)
		if v := symbols[c]; v >= 0 {
			symbol = byte(v)
		}
		d.write(symbol)
	}
	if d.shift != 8 && d.carry != 0 {
		d.buf = append(d.buf, d.carry)
	}
	return d.buf
}

// Counter 返回 at 所在的 30 秒时间步序号。
func Counter(at time.Time) int64 {
	ms := at.UnixMilli()
	q := ms / StepMillis
	if ms%StepMillis < 0 {
		q--
	}
	return q
}

// Code 返回 secret 在 at 时刻的 6 位 TOTP 验证码。
func Code(secret string, at time.Time) string {
	return hotp(Decode(secret), Counter(at))
}

// hotp 按 RFC 4226 计算给定密钥与计数器的 6 位验证码。
func hotp(key []byte, counter int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", Digits, value%1000000)
}
