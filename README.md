# brainium-tools

org-mode で書いた個人の知識リポジトリ(brainium 形式)を扱う Go 製のツール群。

- `orglint` — 規約の検査と、本文段落の折り返しの自動修正
- `orgparse` — org ファイルを parser で解析した木を出す。書いた記法が意
  図どおりに解釈されたかを agent が確かめるためのもので、`-lines A-B`
  を渡すとその行と重なる節点だけを出す
- `notesearch` — `notes/` の BM25 全文検索。原文の抜粋か見出しの木を返す
- `notetree` — ノートの目次を出す。agent が目次をたどって読む範囲を選ぶ
  ためのもので、引数なしなら `notes/` 全体を冒頭の文と第 1 階層の見出し
  で、パスを渡すとそのファイルを行範囲付きの木で出す。木は丸ごと読むほ
  うが安い部分を畳み、出力は `-max-bytes` に収まるまで削る
- `notestatus` — 精錬待ち(`draft` と `:STALE_AFTER:` 超過)のノートの列挙
- `notesearch-eval` — 評価クエリ集で `notesearch` のランキングを測る
- `orgedit` — capture・プロパティ・TODO 状態・移動・archive などの編集を、
  Emacs の org の操作と同じ結果になるように行う。agent が見出しやドロワ
  ーを手で書く代わりに使う
- `orgtask` — first-step が次に一手を切り出す task を `tasks.org` から選
  び、`:CURRENT_STEP:` などの書き込みと完了の capture とコミットまでを
  決定的に行う
- `tasklog` — task と inbox を `tasks/events/` のイベントログで読み書き
  する。`orgedit` の task 用の操作と `orgtask` を置き換える
- `taskweb` — task と inbox の一覧と、期限切れと今日から 7 日の
  SCHEDULED・DEADLINE(`/agenda`)を Web ページで出す
  - 一覧は期限切れと今日の予定・本人の手作業待ち(`handoff`)・進行中
    (`prop:WORKING`)・inbox を list の前に置き、SCHEDULED が明日以降の
    task は「先送り」に畳む
  - 行は `j` / `k` で選び、`Enter` かクリックでその場に開く(`?` でキー
    の表)
  - task の本文と org ファイル(`/file/`)は HTML に組み、`[[id:...]]` を
    task か org ファイルのページへのリンクにする
  - 既定は読み取り専用。`-tasklog <tasklog のパス>` を渡すと、画面から
    完了・中止(archive へ送る)、list の移動、優先度、先送り(SCHEDULED
    の書き換え)、capture ができる。書き込みは `tasklog` を呼んで行う。
    認証は無く、届く相手は誰でも書けるので、待ち受けるアドレスで絞る
- `taskweb-tailnet` — `taskweb` のページを、自前の Tailscale ノードとし
  て tailnet の中だけに HTTPS で出す。tailscale.com に依存するので別
  module(`cmd/taskweb-tailnet`)の別パッケージにしてある

汎用化はしていない。下の構成と規約に揃えたリポジトリで使う前提で、
ディレクトリ名や検査内容は設定で変えられない。

## 使い方

```console
$ nix run github:Warashi/brainium-tools#orglint -- .
$ nix run github:Warashi/brainium-tools#notesearch -- <query>
```

自分のリポジトリの flake から使うときは input に足し、
`packages.<system>.default` を devShell に入れる。リポジトリルートは
作業ディレクトリから `.git` を辿って決めるので、どのディレクトリからでも呼べる。

## 前提とするリポジトリの構成

- `inbox.org` — org-capture の投入先
- `tasks.org` — TODO 管理。`tasks.org_archive` は ID の供給元としてだけ読む
- `journal/<YYYY>/<YYYY-MM-DD>.org` — デイリーノート
- `notes/` — 恒久ノート。フラット配置で、ファイル名は英語の kebab-case
- `work/` — 進行中の作業ファイル。命名は `notes/` と同じで、task ごとに `work/<slug>/` を 1 段だけ置ける

## orglint が検査する規約

- ID の重複と `id:` リンク先の存在
- ファイル配置と命名規則。org 以外も含めて、`notes/` にはサブディレクトリを置かず、`work/` には kebab-case のサブディレクトリを 1 段まで置く
- `README.org` を除く全ファイルのファイルレベル `:ID:` と `#+title:`
- `inbox.org` の capture 見出しの `:ID:` と `:CAPTURED:`
- `notes/` の成熟度。`:STATUS:` は `draft` / `stable` / `deprecated` の
  いずれかで、`stable` なら `:VERIFIED:` が必須。`:VERIFIED:` と
  `:STALE_AFTER:` は org の日付として読めること
- 本文段落の折り返し(全角幅換算 70 桁、Emacs の `fill-column` 70 相当)。
  行のつなぎ方は `fill-separate-heterogeneous-words-with-space` を `t` に
  した Emacs に合わせ、つなぎ目の両側が和文のときだけ詰める。コメント
  行も Emacs の `org-fill-paragraph` と同じく、`#` だけの行で区切った段
  落ごとに、継続行の頭に 1 行目の `# ` などを付けて折り返す。comment
  ブロックの中は空行で区切った素の文章として折り返し、リストやキーワー
  ド行もつなぐ。ブラケットリンクは org の parser がリンクと解析した
  ものだけ記法を幅に数えないので、コード表記と重なる行では Emacs の
  表示と桁数が異なる
- `tasks.org` の 1 task が 40 行以内であること

`orglint -fix` は折り返しを直す。`orglint -fix-only` は検査せずに同じ
修正だけをするので、treefmt の formatter に使える。

## notesearch

```console
$ notesearch <query>                 # 原文の抜粋付き
$ notesearch -format tree <query>    # 一致した節の位置と第 1 階層の目次
$ notesearch -format json <query>
$ notesearch -format paths <query>
```

text と tree は、ヒットしたノートとリンクでつながる `notes/` のノートを
`Links:` に並べる。順位には効かない。検索語が重ならなくても 1 手で届く
ノートを見せるためのもの。

## orgedit

```console
$ orgedit help
$ orgedit list                     # ID を持つ見出しの一覧
$ orgedit capture -title '見出し' < body.txt   # 1 行目に新しい ID
$ orgedit set-property -now <ID> WORKING
$ orgedit delete-property <ID> WORKING
$ orgedit todo <ID> DONE
$ orgedit set-tags <ID> handoff weekend
$ orgedit priority <ID> A          # -none で外す
$ orgedit schedule <ID> 2026-11-18 09:00-10:00   # 時刻は省略可。-none で外す
$ orgedit move <ID> -parent <節の ID> -first   # 節の先頭へ
$ orgedit move <ID> -before <兄弟の ID>
$ orgedit journal <capture の ID>   # :CAPTURED: の日のデイリーノートへ
$ orgedit archive <ID>             # <ファイル>_archive の末尾へ
```

見出しは `:ID:` で指し、書き換えたファイルをリポジトリルートからの相対
パスで 1 行ずつ出す。リポジトリは作業ディレクトリから決め、別の場所から
は `orgedit -C <dir> ...` で指す。git には触らない。読んでから書くまでの間に他の書き
手がファイルを変えていたら、読み直してかけ直す。各操作が Emacs の org
と同じ結果になることは、`internal/orgedit` の差分テストが batch の Emacs
と突き合わせて確かめる。

archive は Emacs と同じく、`ARCHIVE_FILE` に開いたファイルのパスを
home を `~` と略して書く。本人の Emacs と別のパスで開くコンテナなどで
は、`ORGEDIT_ARCHIVE_FILE_ROOT` に本人の環境のリポジトリルート(例:
`~/ghq/github.com/<owner>/<repo>`)を渡す。

## orgtask

```console
$ orgtask next [-keep-working <ID>]...   # 一手を切り出す task を選んで出す
$ orgtask current                  # :CURRENT_STEP: のある task
$ orgtask step <ID> '<一手>'       # :CURRENT_STEP: を書く
$ orgtask drop-step
$ orgtask done                     # 一手を capture し、その task を出す
$ orgtask claude                   # :CURRENT_STEP: を :WORKING: に替える
$ orgtask repo <ID> github.com/<owner>/<repo>...   # 要らなければ -
$ orgtask unwork <ID>
```

`next` は `Next` 節の `TODO` / `WIP` を、優先度(無ければ B)、期日
(`DEADLINE`、無ければ `SCHEDULED`)、`WIP`、`:handoff:`、ファイルの順
で並べて先頭を選ぶ。期日は日付だけで比べる。`:WORKING:` 付き、
`SCHEDULED` が未来(時刻があれば時刻まで見る)か時刻の範囲の終わりを
過ぎたもの、平日の `:weekend:`、
`:REPO:` が `:WORKING:` 付きの task と重なるものは外す。完了した task
の `:WORKING:` は見ない。`Next` に候補が無ければ `Someday` の先頭を `Next` の末尾へ移す。出力の
`status:` は `candidate`・`need-repo`(`:REPO:` が無い)・
`stale-working`(今日より前の `:WORKING:` がある)・`none` のどれかで、
task を出すときは `lines:` に `tasks.org` の行範囲を添える。時刻の範囲
の終わりを過ぎて外した `Next` / `Someday` の task は、付け直されるまで
候補に出てこないので、どの `status:` でも 1 件ずつ `ended: <ID> <見出し>` で
知らせる。`:REPO:` の
`-` はリポジトリが要らないことを表し、どの task とも重ならない。

書くサブコマンドは、書いたファイルだけを定型のメッセージでコミットする。
書く前に、書くファイルにまだコミットされていない変更があれば、何も書か
ずに終了コード 3 で止まる。

## tasklog

task と inbox を、全 clone が共有する週ごとの追記ログ
`tasks/events/<ISO 年>-W<週>.jsonl` に 1 行 1 イベントで積む。イベントは
task の 1 つのキー(`title`・`state`・`priority`・`scheduled`・
`deadline`・`closed`・`body`・`list`・`order`・`tag:<名前>`・`prop:<名前>`)に値
を書く操作で、キーごとに時計の後のものが勝つ(時計が同じなら値の大き
い方)。どの順に畳んでも同じ状態になるので、clone 間は同じディレクトリ
の `.gitattributes` の `merge=union` で、merge・cherry-pick・rebase と
も手作業なしに合流する。

```console
$ tasklog capture -title <見出し> < 本文      # inbox に足し、ID を出す
$ tasklog list [LIST...]                     # Next・Waiting・Someday・inbox・archive
$ tasklog show <ID>
$ tasklog set <ID> KEY=VALUE...              # 空なら消す、- なら標準入力
$ tasklog todo <ID> DONE                     # closed と repeater も扱う
$ tasklog move <ID> <LIST> [-before|-after <ID>]
$ tasklog work <ID>                          # prop:WORKING に今の時刻
$ tasklog journal <ID>                       # inbox の entry をデイリーノートへ
$ tasklog next | current | step <ID> '<一手>' | drop-step | done | claude
```

`next` 以下は `orgtask` と同じ規則で選ぶ。並びは
`order` を数で比べ、同じなら ID の順。渡した一手は全体で 1 つの値で、
task ごとには持たない。書き込みは同じ作業ツリーの書き手を flock で直列
にし、専用の一時 index でコミットを作って HEAD を比較つきで進める。
コミットに失敗したら終了コード 3 で、書いた行は次の書き込みのコミット
に入る。読み出しは clone ごとのキャッシュ(`.git/tasklog/`)から、追記
された分だけを畳む。

## 開発

```console
$ nix develop
$ go test ./...
$ nix flake check
$ nix fmt
```

`internal/org` の parser は Emacs の org-element と木が、`internal/orgedit`
の操作は Emacs の org と結果のファイルが一致するかを差分テストで確かめ
る。`emacs` が PATH に無ければ `go test` では飛ばし、`nix flake check`
の `org-element-diff` が必ず走らせる。手元の org ファイル群と比べるとき
は `ORG_DIFF_CORPUS=<dir>` を渡す。

```console
$ nix shell --inputs-from . nixpkgs#emacs-nox -c env ORG_DIFF_CORPUS=<dir> go test ./internal/org
```

## ライセンス

GPL-3.0-or-later。全文は `LICENSE`。
