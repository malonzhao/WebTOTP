package config

import (
	"maps"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	processEnv := map[string]string{
		"HOME":  "/home/tester",
		"SHELL": "/bin/sh",
		"EMPTY": "",
	}
	tests := []struct {
		name    string
		content string
		want    map[string]string
	}{
		{
			name:    "plain assignments",
			content: "A=1\nB=two words\n",
			want:    map[string]string{"A": "1", "B": "two words"},
		},
		{
			name:    "comments and blank lines",
			content: "# comment\n\n   \n  # indented comment\nA=1\n\t\nB=2",
			want:    map[string]string{"A": "1", "B": "2"},
		},
		{
			name:    "inline comment after unquoted value",
			content: "A=value # trailing comment\nB=x#y\n",
			want:    map[string]string{"A": "value", "B": "x"},
		},
		{
			name:    "export prefix and spaces around equals",
			content: "export A=1\nexport\tB = 2\n  C  =  3  \nexport=4\n",
			want:    map[string]string{"A": "1", "B": "2", "C": "3", "export": "4"},
		},
		{
			name:    "empty values",
			content: "A=\nB=''\nC=\"\"\n",
			want:    map[string]string{"A": "", "B": "", "C": ""},
		},
		{
			name:    "single quotes are literal",
			content: "A='  spaced # not comment ${HOME} \\n'\nB='x' # comment\n",
			want:    map[string]string{"A": "  spaced # not comment ${HOME} \\n", "B": "x"},
		},
		{
			name:    "double quotes with escapes and expansion",
			content: "A=\"line1\\nline2\\t\\\"q\\\" \\\\ \\$ \\x\"\nB=\"# ${HOME} \" # comment\n",
			want:    map[string]string{"A": "line1\nline2\t\"q\" \\ $ \\x", "B": "# /home/tester "},
		},
		{
			name:    "expansion from process environment",
			content: "A=${HOME}/data\nB=${SHELL}${HOME}\n",
			want:    map[string]string{"A": "/home/tester/data", "B": "/bin/sh/home/tester"},
		},
		{
			name:    "expansion from earlier key",
			content: "BASE=/srv\nDIR=${BASE}/otp\nNESTED=\"${DIR}/db\"\n",
			want:    map[string]string{"BASE": "/srv", "DIR": "/srv/otp", "NESTED": "/srv/otp/db"},
		},
		{
			name:    "process environment wins inside expansion",
			content: "HOME=/ignored\nA=${HOME}\n",
			want:    map[string]string{"HOME": "/ignored", "A": "/home/tester"},
		},
		{
			name:    "later key is not yet defined",
			content: "A=${LATER}x\nLATER=1\n",
			want:    map[string]string{"A": "x", "LATER": "1"},
		},
		{
			name:    "undefined and empty references",
			content: "A=[${UNDEFINED}]\nB=[${EMPTY}]\n",
			want:    map[string]string{"A": "[]", "B": "[]"},
		},
		{
			name:    "escaped and bare dollar signs",
			content: "A=\\${HOME}\nB=$HOME\nC=cost$\n",
			want:    map[string]string{"A": "${HOME}", "B": "$HOME", "C": "cost$"},
		},
		{
			name:    "database url from env example",
			content: "DATABASE_URL=file:${HOME}/.otp/otp.db\n",
			want:    map[string]string{"DATABASE_URL": "file:/home/tester/.otp/otp.db"},
		},
		{
			name:    "windows line endings and byte order mark",
			content: "\ufeffA=1\r\nB=\"2\"\r\n",
			want:    map[string]string{"A": "1", "B": "2"},
		},
		{
			name:    "later duplicate wins",
			content: "A=1\nA=2\n",
			want:    map[string]string{"A": "2"},
		},
		{
			name:    "multibyte value",
			content: "A=密钥\n",
			want:    map[string]string{"A": "密钥"},
		},
		{
			name:    "dotted and dashed keys",
			content: "a.b-c=1\n",
			want:    map[string]string{"a.b-c": "1"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseDotEnv(tc.content, mapLookup(processEnv))
			if err != nil {
				t.Fatalf("parseDotEnv error: %v", err)
			}
			if !maps.Equal(got, tc.want) {
				t.Fatalf("parseDotEnv = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseDotEnvMalformedLines(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantLine string
	}{
		{"missing equals", "A=1\nJUST_A_NAME\n", "line 2:"},
		{"no name", "=value\n", "line 1:"},
		{"invalid name character", "A=1\n\nKEY WITH SPACE=1\n", "line 3:"},
		{"unterminated single quote", "A='open\n", "line 1:"},
		{"unterminated double quote", "# c\nA=\"open\n", "line 2:"},
		{"text after closing quote", "A=\"x\"y\n", "line 1:"},
		{"unterminated reference", "A=${HOME\n", "line 1:"},
		{"empty reference", "A=1\nB=${}\n", "line 2:"},
		{"invalid reference name", "A=${HO-ME}\n", "line 1:"},
		{"export without assignment", "export A\n", "line 1:"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseDotEnv(tc.content, mapLookup(nil))
			if err == nil {
				t.Fatal("parseDotEnv succeeded, want error")
			}
			if !strings.Contains(err.Error(), tc.wantLine) {
				t.Fatalf("error %q does not contain %q", err, tc.wantLine)
			}
		})
	}
}

func TestParseDotEnvErrorOmitsValue(t *testing.T) {
	_, err := parseDotEnv("ENCRYPTION_KEY=\"super-secret-value\n", mapLookup(nil))
	if err == nil {
		t.Fatal("parseDotEnv succeeded, want error")
	}
	if strings.Contains(err.Error(), "super-secret-value") {
		t.Fatalf("error %q contains the value", err)
	}
}

func TestReadDotEnvMissingFile(t *testing.T) {
	got, err := ReadDotEnv(t.TempDir(), mapLookup(nil))
	if err != nil {
		t.Fatalf("ReadDotEnv error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ReadDotEnv = %v, want empty", got)
	}
}

func TestReadDotEnvReportsPathAndLine(t *testing.T) {
	dir := writeDotEnv(t, "A=1\nB=2\nbroken line\n")
	_, err := ReadDotEnv(dir, mapLookup(nil))
	if err == nil {
		t.Fatal("ReadDotEnv succeeded, want error")
	}
	if !strings.Contains(err.Error(), dir) || !strings.Contains(err.Error(), "line 3:") {
		t.Fatalf("error %q does not name the file and line 3", err)
	}
}
