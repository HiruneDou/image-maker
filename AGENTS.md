# image-maker 開発メモ

OpenRouter の Image API で画像を生成する、Go 製の stdio 型 MCP サーバー。

## 方針: ライブラリは独自実装より先に確認する

- MCP は公式 SDK（`github.com/modelcontextprotocol/go-sdk`）を使う。
- Go のバージョンなどが原因でライブラリが使えない場合でも、**独自実装に切り替える前に必ずユーザーに確認する**。
  - 例: SDK が要求する Go のバージョンが環境より新しい、依存が解決できない、など。
  - 先に取れる選択肢を提示する（Go のアップグレード、SDK のバージョン固定、別ライブラリ、独自実装）。ユーザーの承認なしに独自実装へ進まない。
- 過去にこれを怠り、Go 1.20 の環境で SDK の代わりに JSON-RPC を自前実装した経緯がある（現在は SDK に置き換え済み）。

## 構成

- `main.go`: サーバーの組み立てと stdio 起動
- `tools.go`: ツール定義（入力スキーマ。モデル向けの説明をここに書く）
- `openrouter.go`: OpenRouter API 呼び出し、画像の保存
- `main_test.go`: SDK のインメモリ transport と `httptest` のモック API を使ったテスト

## 設定（環境変数）

- `.env` は `godotenv` で読む（カレントディレクトリ、次に実行ファイルのディレクトリ）。既存の環境変数は上書きしない。

- `OPENROUTER_API_KEY`（必須）
- `OPENROUTER_IMAGE_MODEL`: `model` 省略時の既定モデル
- `IMAGE_MAKER_OUTPUT_DIR`: 保存先（既定は `./generated-images`）
- `OPENROUTER_BASE_URL`: API のベース URL（既定は `https://openrouter.ai/api/v1`）

## 仕様メモ

- モデルごとの対応パラメータは検証しない。指定された引数だけをそのまま API に渡し、API がエラーを返したらエラーで終了する。
- 参照画像（`input_images`）はローカルパスを受け取り、data URL に変換して `input_references` に入れる。
- 生成完了時は保存した画像のフルパスを返す。
- ビルド: `go build -o image-maker.exe .` / テスト: `go test ./...`
