package prose_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tetzng/typolice/internal/prose"
)

func TestCommands(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{
		"aws s3 cp local s3://bucket/\nnpm install typescript\naws s3",
		"例はaws s3 cp github s3://bucket/です。aws s3を使う。",
		"aws s3 cp s3://bucket/ github; aws s3 is available.",
		"aws s3 ls | grep github | sort, then use aws s3.",
		"aws ec2 describe-instances --profile github. See aws s3.",
		"Run npm install --save-dev typescript openai and read about aws s3.",
		"npm i @github/typescript typescript@5.0.0、aws s3",
		"npm install typescript aws s3",
		"  $ github --version\r\naws s3",
		"% echo 'Chat GPT' | grep github # aws s3",
		"echo github | grep typescript\naws s3",
		"cat github | grep typescript; aws s3",
		"printf 'Chat GPT' | grep github, aws s3",
		"# aws s3\n\n`github`\n~~~\n$ github\n~~~",
		"aws s3 | storage",
		"Our aws s3 backup is ready.",
		"myaws s3 cp local\naws s3",
		"aws s3 cpus",
		"aws s3 cp-test",
		"$ echo $HOME github; aws s3",
		"npm install typescript@^5 github; aws s3",
		"npm install typescript | grep github; aws s3",
		"aws s3 cp local s3://bucket/ npm install typescript aws s3",
		"`aws s3 cp` and aws s3",
		"[aws s3](github \"Run `npm install typescript`\")",
	} {
		i := strings.LastIndex(text, "aws s3")
		want := []prose.Match{{Start: i, End: i + 6, Preferred: "Amazon S3"}}
		if got := m.Scan(text); !slices.Equal(got, want) {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
}

func TestCommandBoundaries(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{
		"$ cp . github; Github",
		"$ cp .. github; Github",
		"aws s3 cp . github; Github",
		"npm install . github; Github",
		"npm install typescript and Github",
		`import React, { useEffect } from "typescript"; Github`,
		`import foo, * as bar from "openai"; Github`,
		`echo "Typescript | Github" | grep github; Github`,
		"We can draw from github import requirements.",
		"from github import requirements.",
		"from openai import Github as gh; Github",
	} {
		i := strings.LastIndex(strings.ToLower(text), "github")
		want := []prose.Match{{Start: i, End: i + 6, Preferred: "GitHub"}}
		if got := m.Scan(text); !slices.Equal(got, want) {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
}

func TestQuotedPipeInProse(t *testing.T) {
	text := `printf "Typescript | Github" is the label.`
	want := []prose.Match{
		{Start: 8, End: 18, Preferred: "TypeScript"},
		{Start: 21, End: 27, Preferred: "GitHub"},
	}
	if got := matcher(t).Scan(text); !slices.Equal(got, want) {
		t.Errorf("%q got %v want %v", text, got, want)
	}
}

func TestPackages(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{
		"Typescript uses npm install typescript.",
		"npm install typescriptでTypescriptを使う。",
		"npm install typescript. Typescript is useful.",
		"import 'typescript'; Typescript",
		"import ts from \"typescript\"; Typescript",
		"import typescript from 'typescript'; Typescript",
		"import typescript\nTypescript",
		"import github as gh; Typescript",
		"import github, typescript # Typescript",
		"from openai import github as gh\nTypescript",
		"[broken](npm install typescript and Typescript)",
		"from openai import Client\nTypescript",
		"require('typescript'); import(\"typescript\"); Typescript",
		"import \"github.com/tetzng/typolice\" // Typescript",
		"@github/typescript github.com/tetzng/typolice typescript@5 Typescript",
		"Learn how to import Typescript files.",
		"from Typescript to other languages",
		"npm install typescript Typescript",
		"npm install typescript | grep Github; Typescript",
		"npm i typescript | grep Github | cat OpenAI; Typescript",
		"echo github | grep and github; Typescript",
		"aws s3 cp local s3://bucket/ | grep aws s3; Typescript",
		"aws s3 cp github s3://bucket/ Typescript",
		"$ curl https://github.com?via=github#github # Typescript",
		"aws s3 cp 'Chat GPT' s3://bucket/ | grep github; Typescript",
		"import {Something} from 'typescript'; Typescript",
		"import * as ts from 'typescript'; Typescript",
		"[Typescript](<npm install typescript and github>)",
		"Typescript | Other",
	} {
		i := strings.Index(text, "Typescript")
		want := []prose.Match{{Start: i, End: i + 10, Preferred: "TypeScript"}}
		if got := m.Scan(text); !slices.Equal(got, want) {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
}

func TestCommandOverlays(t *testing.T) {
	m := matcher(t).WithOverlays(map[string][]string{"Local": {"team", "aws", "run npm", "import", "npm"}})
	text := "run npm install team; aws s3 cp team s3://bucket/\nimport 'team'; team"
	i := strings.LastIndex(text, "team")
	want := []prose.Match{{Start: i, End: i + 4, Preferred: "Local"}}
	if got := m.Scan(text); !slices.Equal(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestLowercaseServiceNames(t *testing.T) {
	m := matcher(t)
	_, services := dictionaries(t)
	for name := range services {
		_, suffix, _ := strings.Cut(name, " ")
		checkFull(t, m, "aws "+strings.ToLower(suffix), name)
	}
}

func TestPackageWordsInProse(t *testing.T) {
	m := matcher(t)
	for _, text := range []string{
		"Migrating from typescript",
		"We import typescript",
		"How to require typescript",
		"my-npm install typescript",
		"import typescript.",
	} {
		i := strings.Index(text, "typescript")
		want := []prose.Match{{Start: i, End: i + 10, Preferred: "TypeScript"}}
		if got := m.Scan(text); !slices.Equal(got, want) {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
}
