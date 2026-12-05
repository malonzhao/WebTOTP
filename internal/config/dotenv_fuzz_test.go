package config

import (
	"maps"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// dotEnvFuzzEnv 是 FuzzParseDotEnv 使用的进程环境，与 TestParseDotEnv 相同。
var dotEnvFuzzEnv = map[string]string{
	"HOME":  "/home/tester",
	"SHELL": "/bin/sh",
	"EMPTY": "",
}

// dotEnvFuzzSeed 是取自示例测试的一条种子及其期望结果，wantLine 非空时期望出错。
type dotEnvFuzzSeed struct {
	content  string
	want     map[string]string
	wantLine string
}

// dotEnvFuzzSeeds 是 FuzzParseDotEnv 的种子语料，输入与期望取自 dotenv_test.go 的示例测试。
var dotEnvFuzzSeeds = []dotEnvFuzzSeed{
	{content: `A=pa\$word` + "\n" + `B=pa\\$word` + "\n" + `C=\${HOME}/x` + "\n" + `D=\${unclosed` + "\n" + `E=\$` + "\n", want: map[string]string{"A": `pa\$word`, "B": `pa\\$word`, "C": "${HOME}/x", "D": `\${unclosed`, "E": `\$`}},
	{content: "A=`file:/data/data.db`\nB=`it's \"quoted\" # kept` # comment\nC=`${HOME}/x`\n", want: map[string]string{"A": "file:/data/data.db", "B": `it's "quoted" # kept`, "C": "/home/tester/x"}},
	{content: "A=1\nB=two words\n", want: map[string]string{"A": "1", "B": "two words"}},
	{content: "# comment\n\n   \n  # indented comment\nA=1\n\t\nB=2", want: map[string]string{"A": "1", "B": "2"}},
	{content: "A=value # trailing comment\nB=x#y\n", want: map[string]string{"A": "value", "B": "x"}},
	{content: "export A=1\nexport\tB = 2\n  C  =  3  \nexport=4\n", want: map[string]string{"A": "1", "B": "2", "C": "3", "export": "4"}},
	{content: "A=\nB=''\nC=\"\"\n", want: map[string]string{"A": "", "B": "", "C": ""}},
	{content: "A='  spaced # not comment ${HOME} \\n'\nB='x' # comment\n", want: map[string]string{"A": "  spaced # not comment ${HOME} \\n", "B": "x"}},
	{content: "A=\"line1\\nline2\\t\\\"q\\\" \\\\ \\$ \\x\"\nB=\"# ${HOME} \" # comment\n", want: map[string]string{"A": "line1\nline2\\t\\\"q\\\" \\\\ \\$ \\x", "B": "# /home/tester "}},
	{content: `JWT_SECRET="a\\b"` + "\n", want: map[string]string{"JWT_SECRET": `a\\b`}},
	{content: `A="line\nbreak"` + "\n" + `B="cr\rhere"` + "\n" + `C="a\\nb"` + "\n", want: map[string]string{"A": "line\nbreak", "B": "cr\rhere", "C": "a\\\nb"}},
	{content: `A="quote\"inside"` + "\n" + `B="ends\"" # c` + "\n" + `C="trail\"` + "\n", want: map[string]string{"A": `quote\"inside`, "B": `ends\"`, "C": `trail\`}},
	{content: `A=\${HOME}` + "\n" + `B="\${HOME}"` + "\n" + `C='\${HOME}'` + "\n", want: map[string]string{"A": "${HOME}", "B": "${HOME}", "C": `\${HOME}`}},
	{content: "A=${HOME}/data\nB=${SHELL}${HOME}\n", want: map[string]string{"A": "/home/tester/data", "B": "/bin/sh/home/tester"}},
	{content: "BASE=/srv\nDIR=${BASE}/otp\nNESTED=\"${DIR}/db\"\n", want: map[string]string{"BASE": "/srv", "DIR": "/srv/otp", "NESTED": "/srv/otp/db"}},
	{content: "HOME=/ignored\nA=${HOME}\n", want: map[string]string{"HOME": "/ignored", "A": "/home/tester"}},
	{content: "A=${LATER}x\nLATER=1\nDATABASE_URL=file:${DATA_DIR}/data.db\nDATA_DIR=/data\n", want: map[string]string{"A": "1x", "LATER": "1", "DATABASE_URL": "file:/data/data.db", "DATA_DIR": "/data"}},
	{content: "URL=\"${DIR}/db\"\nDIR=${ROOT}/otp\nROOT=${HOME}/srv\n", want: map[string]string{"URL": "/home/tester/srv/otp/db", "DIR": "/home/tester/srv/otp", "ROOT": "/home/tester/srv"}},
	{content: "A=a${B}\nB=b${A}\nSELF=[${SELF}]\nC=${A}\n", want: map[string]string{"A": "ab", "B": "b", "SELF": "[]", "C": "ab"}},
	{content: "A=${SHELL}\nSHELL=/bin/zsh\nB=${SHELL}\n", want: map[string]string{"A": "/bin/sh", "SHELL": "/bin/zsh", "B": "/bin/sh"}},
	{content: "A=${X}\nX=1\nX=2\n", want: map[string]string{"A": "2", "X": "2"}},
	{content: "A=${LIT}\nLIT='${HOME}'\n", want: map[string]string{"A": "${HOME}", "LIT": "${HOME}"}},
	{content: "A=[${UNDEFINED}]\nB=[${EMPTY}]\n", want: map[string]string{"A": "[]", "B": "[]"}},
	{content: "A=\\${HOME}\nB=$HOME\nC=cost$\n", want: map[string]string{"A": "${HOME}", "B": "$HOME", "C": "cost$"}},
	{content: "DATABASE_URL=file:${HOME}/.WebTOTP/data.db\n", want: map[string]string{"DATABASE_URL": "file:/home/tester/.WebTOTP/data.db"}},
	{content: "\ufeffA=1\r\nB=\"2\"\r\n", want: map[string]string{"A": "1", "B": "2"}},
	{content: "A=1\nA=2\n", want: map[string]string{"A": "2"}},
	{content: "A=密钥\n", want: map[string]string{"A": "密钥"}},
	{content: "a.b-c=1\n", want: map[string]string{"a.b-c": "1"}},
	{content: "", want: map[string]string{}},
	{content: "A=1\nJUST_A_NAME\n", wantLine: "line 2:"},
	{content: "=value\n", wantLine: "line 1:"},
	{content: "A=1\n\nKEY WITH SPACE=1\n", wantLine: "line 3:"},
	{content: "A='open\n", wantLine: "line 1:"},
	{content: "# c\nA=\"open\n", wantLine: "line 2:"},
	{content: "A=\"x\"y\n", wantLine: "line 1:"},
	{content: "A=${HOME\n", wantLine: "line 1:"},
	{content: "A=1\nB=${}\n", wantLine: "line 2:"},
	{content: "A=${HO-ME}\n", wantLine: "line 1:"},
	{content: "export A\n", wantLine: "line 1:"},
	{content: "A=`open\n", wantLine: "line 1:"},
	{content: "ENCRYPTION_KEY=\"super-secret-value\n", wantLine: "line 1:"},
	{content: "S3cretSecondHalf=${open\n", wantLine: "line 1:"},
}

// dotEnvErrorPattern 是 parseDotEnv 允许返回的全部错误文本，只含行号与固定消息，不含行内容。
var dotEnvErrorPattern = regexp.MustCompile(`^line ([1-9][0-9]*): (missing variable name|expected "=" after the variable name|unterminated quoted value|unexpected characters after quoted value|unterminated double-quoted value|unterminated or invalid \$\{\.\.\.\} reference|empty \$\{\} reference)$`)

func FuzzParseDotEnv(f *testing.F) {
	seeds := make(map[string]dotEnvFuzzSeed, len(dotEnvFuzzSeeds))
	for _, s := range dotEnvFuzzSeeds {
		seeds[s.content] = s
		f.Add(s.content)
	}
	f.Fuzz(func(t *testing.T, content string) {
		got, err := parseDotEnv(content, mapLookup(dotEnvFuzzEnv))
		lines := strings.Split(strings.TrimPrefix(content, "\ufeff"), "\n")
		if seed, ok := seeds[content]; ok {
			switch {
			case seed.wantLine != "" && (err == nil || !strings.HasPrefix(err.Error(), seed.wantLine)):
				t.Fatalf("parseDotEnv(%q) error = %v, want prefix %q", content, err, seed.wantLine)
			case seed.wantLine == "" && (err != nil || !maps.Equal(got, seed.want)):
				t.Fatalf("parseDotEnv(%q) = %q, %v; want %q", content, got, err, seed.want)
			}
		}
		if err != nil {
			m := dotEnvErrorPattern.FindStringSubmatch(err.Error())
			if m == nil {
				t.Fatalf("parseDotEnv(%q) error %q is not a known line error", content, err)
			}
			n, convErr := strconv.Atoi(m[1])
			if convErr != nil || n > len(lines) {
				t.Fatalf("parseDotEnv(%q) error %q names a line outside 1..%d", content, err, len(lines))
			}
			for i, line := range lines[:n] {
				_, _, lineErr := parseDotEnvLine(strings.TrimSuffix(line, "\r"))
				if (lineErr != nil) != (i == n-1) {
					t.Fatalf("parseDotEnv(%q) reported line %d, but line %d error = %v", content, n, i+1, lineErr)
				}
			}
			return
		}
		keys := map[string]bool{}
		for _, line := range lines {
			entry, ok, lineErr := parseDotEnvLine(strings.TrimSuffix(line, "\r"))
			if lineErr != nil {
				t.Fatalf("parseDotEnv(%q) succeeded, but line %q error = %v", content, line, lineErr)
			}
			if ok {
				keys[entry.key] = true
			}
		}
		if len(got) != len(keys) {
			t.Fatalf("parseDotEnv(%q) returned %d variables, want %d", content, len(got), len(keys))
		}
		var b strings.Builder
		quoted := map[string]string{}
		for key, value := range got {
			if !keys[key] {
				t.Fatalf("parseDotEnv(%q) returned key %q that no line defines", content, key)
			}
			for i := 0; i < len(key); i++ {
				if !isDotEnvKeyByte(key[i]) {
					t.Fatalf("parseDotEnv(%q) returned invalid key %q", content, key)
				}
			}
			if !strings.ContainsAny(value, "'\n") {
				b.WriteString(key + "='" + value + "'\n")
				quoted[key] = value
			}
		}
		again, err := parseDotEnv(b.String(), mapLookup(nil))
		if err != nil || !maps.Equal(again, quoted) {
			t.Fatalf("single-quoted round trip of %q = %q, %v; want %q", content, again, err, quoted)
		}
	})
}
