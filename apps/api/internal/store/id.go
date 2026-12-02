package store

import (
	"crypto/rand"
	"encoding/binary"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// cuidBlockSpace 是 4 位 36 进制块的取值范围。
const cuidBlockSpace = 36 * 36 * 36 * 36

// cuidRandomSpace 是 8 位 36 进制随机块的取值范围。
const cuidRandomSpace = cuidBlockSpace * cuidBlockSpace

// cuidCounter 是进程内递增的 id 计数器。
var cuidCounter atomic.Uint64

// cuidFingerprint 是由进程号与主机名得出的 4 位进程指纹。
var cuidFingerprint = makeFingerprint(os.Getpid(), hostname())

// NewID 生成一个 cuid 布局的 25 位 id：c、8 位时间戳、4 位计数器、4 位指纹、8 位随机数，均为 36 进制。
func NewID() string {
	var b strings.Builder
	b.Grow(25)
	b.WriteByte('c')
	b.WriteString(base36Pad(uint64(time.Now().UnixMilli()), 8))
	b.WriteString(base36Pad((cuidCounter.Add(1)-1)%cuidBlockSpace, 4))
	b.WriteString(cuidFingerprint)
	b.WriteString(base36Pad(randomUint64()%cuidRandomSpace, 8))
	return b.String()
}

// base36Pad 把 n 写成 36 进制并左补零或截取末尾，得到恰好 size 位。
func base36Pad(n uint64, size int) string {
	s := strconv.FormatUint(n, 36)
	if len(s) >= size {
		return s[len(s)-size:]
	}
	return strings.Repeat("0", size-len(s)) + s
}

// makeFingerprint 按 cuid 的算法由进程号与主机名得出 4 位指纹。
func makeFingerprint(pid int, host string) string {
	sum := uint64(len(host) + 36)
	for _, r := range host {
		sum += uint64(r)
	}
	return base36Pad(uint64(pid), 2) + base36Pad(sum, 2)
}

// hostname 返回主机名，取不到时返回随机串以保证指纹仍有区分度。
func hostname() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return strconv.FormatUint(randomUint64(), 36)
}

// randomUint64 从 crypto/rand 读取一个随机 64 位整数。
func randomUint64() uint64 {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("store: crypto/rand failed: " + err.Error())
	}
	return binary.LittleEndian.Uint64(buf[:])
}
