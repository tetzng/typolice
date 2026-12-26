# Check a project in five minutes

Use [typolice v0.1.0](installation.md) or a current build. Work in an empty directory.
None of these commands writes changes to the file being checked.

## Try a note

Save the following line as `note.md`.

```markdown
See Github, Chat GPT and `Github`.
```

```console
$ typolice --prose --file note.md
Typo: Github, Preferred: GitHub
Typo: Chat GPT, Preferred: ChatGPT
Total typos found:  2
```

With `--prose`, the last name is protected as inline code. Run
`typolice --prose --diff --file note.md` to see the proposed changes.
Only some high-confidence findings qualify for a preview.

## Share a term and an exception

Save this [dictionary](dictionaries.md) as `team.json`.

```json
{"My Service": ["MyService"]}
```

Save this [configuration](configuration.md) as `project.json`. It
loads the dictionary beside the configuration and accepts one spelling.
The exception applies to that exact spelling and preferred name.

```json
{
  "dictionaries": ["team.json"],
  "allow": {"GitHub": ["Github"]}
}
```

```console
$ typolice --prose --config project.json --explain "Github and MyService"
[review custom] "MyService" -> "My Service" (custom dictionary entry)
Total suggestions: 1
```

To find the dictionary behind a suggestion, inspect one alias.

```console
$ typolice --prose --config project.json --inspect MyService
prose: project 1
[review custom] "MyService" -> "My Service" (custom dictionary entry)
```

## Check more files

```sh
typolice --prose --config project.json --glob '**/*.md' --exclude 'drafts/**' --summary
```

Quote patterns so the CLI expands them. If a pattern selects no text
files, check the working directory, exclusions and
[file selection rules](cli.md#check-files-in-a-repository).

## Choose what should fail a build

Use `--fail-on high` for high-confidence findings and `--fail-on review`
for all findings. Both return 2 when the threshold is reached. A usage
or input error returns 1. Remove the threshold to review findings without
failing the build.

The [integration guide](integrations.md) includes a GitHub Actions example.
Before sharing output, consider `--redact` and avoid passing private text
on the command line.
