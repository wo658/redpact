package setuptoken

import (
	"strings"
	"testing"
)

const authURL = "https://claude.com/cai/oauth/authorize?code=true&client_id=9d1c250a-e61b-44d9-88ed-5944d1962f5e&response_type=code" +
	"&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback&scope=user%3Ainference" +
	"&code_challenge=Xq2b8W1u5yQ0nH3kT7vR9sL4mE6cP2aZ1dF8gJ0hK3o&code_challenge_method=S256&state=Rk3m9Pq2Vx7Lw4Nz8Ty1Bc6Hd5Jf0Gs"

const shortURL = "https://claude.ai/oauth/authorize?I0sIBwzsI-x2zDim9yCFBe-ZwGBwVCmhtBVx_0tELcLk"

const token = "sk-ant-oat01-sample_token_for_parser_tests_only_1234"

func osc8(url, text string) string {
	return "\x1b]8;;" + url + "\x1b\\" + text + "\x1b]8;;\x1b\\"
}

func TestPrompt(t *testing.T) {
	wrapped := authURL[:80] + "\r\n" + authURL[80:160] + "\r\n" + authURL[160:]
	tests := []struct {
		name    string
		out     string
		url     string
		waiting bool
		ok      bool
	}{
		{
			name:    "plain URL then the code prompt",
			out:     "Browser didn't open? Use the url below to sign in:\r\n\r\n" + authURL + "\r\n\r\nPaste code here if prompted > ",
			url:     authURL,
			waiting: true,
			ok:      true,
		},
		{
			name:    "URL wrapped at the terminal width",
			out:     "\x1b[2mBrowser didn't open? Use the url below to sign in:\x1b[22m\r\n\r\n" + wrapped + "\r\n\r\n\x1b[1mPaste code here if prompted\x1b[22m > ",
			url:     authURL,
			waiting: true,
			ok:      true,
		},
		{
			name:    "OSC 8 hyperlink",
			out:     "Browser didn't open? Use the url below to sign in:\r\n" + osc8(authURL, "https://claude.com/cai/oauth/authorize?code=true…") + "\r\nPaste code here if prompted > ",
			url:     authURL,
			waiting: true,
			ok:      true,
		},
		{
			name:    "short link of newer CLIs, as a hyperlink with words placed by cursor moves",
			out:     "Browser didn't open?\x1b[23GUse the URL\x1b[35Gbelow\r\r\n\r\r\n\x1b]8;id=w11hzn;" + shortURL + "\x07\x1b[38;5;246m" + shortURL + "\x1b[39m\x1b]8;;\x07\r\r\n\r\r\n\x1b[2GPaste\x1b[8Gcode\x1b[13Ghere\x1b[18Gif\x1b[21Gprompted\r\r\n",
			url:     shortURL,
			waiting: true,
			ok:      true,
		},
		{
			name: "short link on another host",
			out:  "https://claude.ai.evil.example/oauth/authorize?I0sIBwzsI-x2zDim9yCFBe-ZwGBwVCmhtBVx_0tELcLk\r\nPaste code here if prompted\r\n",
		},
		{
			name: "URL before the prompt line arrives",
			out:  "Browser didn't open? Use the url below to sign in:\r\n\r\n" + authURL + "\r\n",
			url:  authURL,
			ok:   true,
		},
		{
			name: "nothing yet",
			out:  "\x1b[?25l Opening browser to sign in…",
		},
		{
			name: "a look-alike host",
			out:  "https://claude.ai.evil.example/oauth/authorize?code=true&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback\r\nPaste code here if prompted > ",
		},
		{
			name: "another redirect",
			out:  strings.Replace(authURL, "platform.claude.com", "evil.example", 1) + "\r\nPaste code here if prompted > ",
		},
		{
			name: "an API key in the URL",
			out:  authURL + "&x=sk-ant-api03-abc\r\nPaste code here if prompted > ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Prompt(tt.out)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v (url %q)", ok, tt.ok, got.URL)
			}
			if !ok {
				return
			}
			if got.URL != tt.url {
				t.Errorf("URL = %q\nwant  %q", got.URL, tt.url)
			}
			if got.WantsCode != tt.waiting {
				t.Errorf("WantsCode = %v, want %v", got.WantsCode, tt.waiting)
			}
		})
	}
}

func TestToken(t *testing.T) {
	before := "Your OAuth token (valid for 1 year):"
	after := "Store this token securely. You won't be able to see it again."
	tests := []struct {
		name string
		out  string
		want string
	}{
		{
			name: "one line",
			out:  "✓ Long-lived authentication token created successfully!\r\n\r\n" + before + "\r\n\r\n" + token + "\r\n\r\n" + after + "\r\n",
			want: token,
		},
		{
			name: "wrapped and styled",
			out:  "\x1b[32m" + before + "\x1b[39m\r\n\r\n\x1b[1m" + token[:20] + "\r\n" + token[20:] + "\x1b[22m\r\n\r\n" + after,
			want: token,
		},
		{
			name: "words placed by cursor moves",
			out:  "\x1b[2GYour\x1b[7GOAuth\x1b[13Gtoken\x1b[19G(valid\x1b[26Gfor\x1b[30G1\x1b[32Gyear):\r\r\n\r\r\n\x1b[2G" + token + "\r\r\n\r\r\n\x1b[2GStore  this token securely. You won't be able to see it again.\r\r\n",
			want: token,
		},
		{
			name: "no closing line yet",
			out:  before + "\r\n\r\n" + token[:20],
		},
		{
			name: "something else between the lines",
			out:  before + "\r\n" + token + " and more\r\n" + after,
		},
		{
			name: "not a setup token",
			out:  before + "\r\nsk-ant-api03-sample_token_data\r\n" + after,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Token(tt.out)
			if ok != (tt.want != "") || got != tt.want {
				t.Fatalf("Token = %q, %v; want %q", got, ok, tt.want)
			}
		})
	}
}

func TestCheckCode(t *testing.T) {
	for _, code := range []string{"Ab3_x-Y9.z~Q#Rk3m9Pq2Vx7Lw4Nz8Ty1Bc6Hd5Jf0Gs", "abc"} {
		if err := CheckCode(code); err != nil {
			t.Errorf("CheckCode(%q) = %v", code, err)
		}
	}
	for _, code := range []string{"", "has space", "line\nbreak", strings.Repeat("a", 2049), "a\x1b[2J"} {
		if err := CheckCode(code); err == nil {
			t.Errorf("CheckCode(%q) = nil, want an error", code)
		}
	}
}
