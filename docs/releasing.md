# How to publish a version

The program looks for new versions in the [project's releases](https://github.com/juliocesar-jc/re-nascido/releases) and **only offers final versions**. On its own it ignores drafts, everything marked as a pre-release and any tag that is not just numbers, such as `v1.0.1-rc1` or `v1.0.1-beta`.

The tag is the version's name on GitHub. The examples below use 1.0.1.

## The short way

A robot ([release-please](https://github.com/googleapis/release-please), started by `.github/workflows/versions.yml`) does the work:

1. Merge the changes into `main`, by commenting `/merge` on each PR. As soon as there is a `feat`, a `fix` or a `perf` that was not published yet, the robot opens a PR called **chore(main): release X.Y.Z**, with the number, the `CHANGELOG.md` and the version in the READMEs. It updates that PR by itself after every merge.
2. Read the notes in the comment the robot leaves on that PR. To try the program first, download the file of that PR's **build** check.
3. To publish, comment `/merge` on that PR. The robot creates the tag, builds the file, publishes the release and checks the download. It takes a few minutes. **There is no way back:** the program starts offering the version to everybody.

Nothing is published while nobody comments `/merge` on that PR.

- **The number:** a `fix` raises the last one (1.0.1 to 1.0.2), a `feat` the middle one (1.0.1 to 1.1.0) and a `!` or `BREAKING CHANGE` the first one. To choose another, put `Release-As: 1.0.5` at the end of the message of any commit that goes to `main`.
- **The notes:** the Portuguese comes from a line at the end of the message of each commit, `Nota:`, written for who plays. The English comes from `CHANGELOG.md`. A change without that line shows up in English in the Portuguese part. The notes of a published release can still be edited; its tag and its files cannot.

```
fix(panel): clear the old server address when the launcher opens

Nota: O launcher agora apaga sozinho o endereço que uma versão antiga deixou na Steam.
```

**It needs, once:** Settings > Actions > General > **Allow GitHub Actions to create and approve pull requests**. Without it the robot cannot open the PR.

**If it fails after the tag exists,** open the run in **Actions > Versions** and use **Re-run failed jobs**. The release stays a draft, which nobody receives, until the last step. If that does not solve it, finish the draft by hand, with steps 1 and 2b below.

The rest of this page is how each part works, and how to do it by hand.

## First: merging a PR into main

GitHub's **Merge** button records the name in the account's profile. That is why it is blocked, and a bot does the merging, signed by the owner's account with the address GitHub gives it to keep the real e-mail out:

1. Open the PR and wait for the **build** check to turn green (the bot also waits, for up to 25 minutes).
2. Write a comment on the PR with just `/merge`.
3. In one or two minutes the PR shows as merged. If something prevents it, the bot writes the reason on the PR itself. Fix it and comment `/merge` again.

You can also use **Actions > Merge PR > Run workflow**, with the PR number. Only the repository owner can. The bot is `.github/workflows/merge.yml`.

Editing files on the GitHub website also records that name. The bot merges such a PR as a single commit, signed as the others, but the original commits remain visible on the PR page.

### Commit messages

They follow [Conventional Commits](https://www.conventionalcommits.org), in English: a type, an optional area and what changed, such as `fix(bots): stand still while down` or `docs(readme): new images`. The types in use are `feat`, `fix`, `docs`, `refactor`, `test`, `build`, `ci`, `style` and `chore`. Write the title of a PR the same way: when the bot joins it into a single commit, the title becomes its message.

## Update and vulnerability notices (Dependabot)

GitHub checks on its own the libraries and actions the project uses (`.github/dependabot.yml`):

- **Security flaw (CVE):** it shows in the **Security** tab, arrives by e-mail according to your GitHub notification settings, and Dependabot opens a PR with the fix.
- **New version:** every Monday it opens a PR for what changed.

In both cases, wait for the **build** check to turn green and comment `/merge`. The fix only reaches players in the next published version.

Dependabot does not change the Go version. It is written in `build.yml`, `release-build.yml`, `build.ps1` and `README.md`.

## 1. Building the file by hand

`RE-NASCIDO.exe` is built by `build.ps1`, which runs the tests, compiles, writes the version number into the file and, if Windows antivirus is on, scans the file with it. On GitHub:

1. Merge the changes into `main`, by commenting `/merge` on the PR.
2. Open **Actions > Build a release** (`release-build.yml`) and click **Run workflow**, on `main`. In the version field, type the tag, such as `v1.0.1`.
3. When it finishes, download the file at the bottom of that run's page. It comes inside a `.zip` named `RE-NASCIDO`. The file is not digitally signed.

Use only the file built for that tag. A test file (`v1.0.1-rc1`) identifies itself as a test: for the final version, build again with `v1.0.1`.

## 2a. Publishing a test version

1. Open **Releases > Draft a new release**.
2. Create the tag `v1.0.1-rc1`, pointing to `main`.
3. Attach the file, named `RE-NASCIDO.exe`.
4. Check **Set as a pre-release**.
5. **Never** check **Set as the latest release**.
6. Click **Publish release**.

Testers download the file from the release page. The program notifies nobody.

## 2b. Publishing a final version by hand

1. Open **Releases > Draft a new release**.
2. Create the tag `v1.0.1`, with nothing after the number, pointing to `main`.
3. Write the notes (see below).
4. Attach the file, with the exact name `RE-NASCIDO.exe`. Only one file with that name.
5. Leave **Set as a pre-release** unchecked.
6. Click **Save draft**. Nobody receives a draft.
7. Go through the list below.
8. Open the draft and click **Publish release**. From then on the program offers the version.

## The notes of a release

Always in Brazilian Portuguese first, in plain sight. The English comes right after it, whole, inside a block that opens with a click:

```markdown
As notas em português.

<details>
<summary><b>In English</b></summary>

The notes in English.

</details>
```

## What to check before publishing

- The notes are in Portuguese first, with the English inside the block.
- The number is higher than that of the last published version.
- The tag is right: `v1.0.1`, with the `v` and three numbers.
- The file is named `RE-NASCIDO.exe` and, in Properties > Details, shows version `1.0.1.1000`.
- The file has been tested: it opens, sets up the game and a match works.
- `CHANGELOG.md` says what changed.
- The version next to the download link in `README.md` and `README.en.md` is the new one, and so is the one in `.release-please-manifest.json`. The link itself always gives the last version.

After publishing, open **Actions > Check the published release**. If it is red, click to read what to fix. That check only looks at the settings and the file name, and does not block publishing.

## If a faulty version went out

1. So that nobody else receives it, open the release and delete it, or check **Set as a pre-release**. The check will turn red in that case, and that is expected.
2. Fix it and publish with a **higher** number, such as `v1.0.2`.

The program never goes back to an earlier version. Anyone who already updated only leaves the faulty version when there is a higher number. Do not replace the file of an already published version: publish another one.
