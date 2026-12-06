## 1. 概要

- ミニマルで、ユーザー自身が主権を持つ ATProtocol 基盤。
- 目標は、既存の ATProtocol エコシステム (Relay, AppView, クライアント) から"見える"こと。
- 実装言語は Go。
- 1 コンテナにつき 1 リポジトリ (1 DID) を扱う。

### 設計原則

| 原則                 | 内容                                                           |
| -------------------- | -------------------------------------------------------------- |
| 主権                 | ID (did:web)、署名鍵、データの置き場所はすべてユーザーが持つ   |
| 平文が正             | 正本は平文 JSON。署名済みリポジトリは build で作る派生物       |
| 明示的な公開         | 公開されるのは build で署名した時点の状態                      |
| 読み取り専用の公開面 | PDS は XRPC の Read API と Firehose を提供する                 |
| オプトイン連合       | Relay へのクロール要求は、Relay ごとに有効化したものにだけ送る |
| 鍵はブラウザに       | 署名鍵はパスキー PRF から導き、ブラウザの中でだけ扱う          |

---

## 2. 全体構成

システムは次の 3 つの要素で構成する。

**管理画面**
任意のZero Trust によるアクセス制御の背後に置く。実装では関知しない。

- Record の CRUD
- Blob のアップロード
- build
  などの機能を持つ。
  build のときは、ブラウザがパスキーの PRF 拡張から署名鍵を導き、commit に署名する。

**PDS**
`workdir/out/` に書き出された署名済みブロックを読み、XRPC の Read API と Firehose (subscribeRepos) で外部に公開する。起動時と一定間隔ごとに、有効化された Relay へクロール要求を送る。

### データの流れ

1. 管理画面から書き込んだ Record と Blob は、平文のまま `workdir/repo/` に保存される。この時点では署名されていないため、検証できない。
2. build を実行すると、サーバーが `workdir/repo/` を走査して MST と未署名 commit を作り、ブラウザが署名を付ける。
3. 署名済みのブロック群は `workdir/out/` に書き出される。
4. PDS は `workdir/out/` を読み、Relay、AppView、クライアントからのリクエストに応える。

---

## 3. ディレクトリ仕様

workdir 直下には `repo` と `out` の 2 つのディレクトリを置く。

### 3.1 repo/

`repo/` には次の 2 種類だけを置く。

**`repo/<nsid>/<rkey>.json`**

- Record 本体で、atproto の JSON 表現で書いた JSON オブジェクト。
- ディレクトリ名は Collection の NSID。
- ファイル名は rkey に拡張子 `.json` を付けたもの。

**`repo/blobs/<cid>`**

- blob の生バイナリ。
- ファイル名は CIDv1 (raw codec, sha2-256) で、アップロード時にサーバーが計算する。

`repo/` に置いただけの状態では署名されていないため、検証できない。

### 3.2 out/

`out/` には次の 2 種類だけを置く。

**`out/<cid>`**

- ブロックのバイナリ。
- ファイル名は CIDv1 (dag-cbor codec, sha2-256)。

**`out/root`**

- 最新 commit の CID をテキストで書いたファイル。

---

## 4. ID (did:web)

- DID は `did:web:<hostname>` を使う。
- DID Document は、ユーザーが `https://<hostname>/.well-known/did.json` に設置する。
- PDS は設定として DID、ハンドル、DID Document を持つ。DID Document は `describeRepo` の応答に使う。

DID Document の要件:

```json
{
	"@context": [
		"https://www.w3.org/ns/did/v1",
		"https://w3id.org/security/multikey/v1",
		"https://w3id.org/security/suites/secp256k1-2019/v1"
	],
	"id": "did:web:example.jp",
	"alsoKnownAs": ["at://example.jp"],
	"verificationMethod": [
		{
			"id": "did:web:example.jp#atproto",
			"type": "Multikey",
			"controller": "did:web:example.jp",
			"publicKeyMultibase": "<署名鍵の公開鍵>"
		}
	],
	"service": [
		{
			"id": "#atproto_pds",
			"type": "AtprotoPersonalDataServer",
			"serviceEndpoint": "https://pds.example.jp"
		}
	]
}
```

---

## 5. 認証とアクセス制御

- 管理画面は Zero Trust でアクセス制御する。
- 管理画面では、次の操作を行う。
  - Record の作成、更新、削除 (`repo/<nsid>/<rkey>.json` への書き込み)
  - Blob のアップロード (`repo/blobs/<cid>` への書き込み)
  - build

---

## 6. build

### 6.1 処理の流れ

1. 管理画面がサーバーに build を要求する。
2. サーバーが `repo/` を走査し、各 Record JSON を DAG-CBOR にエンコードして CID を計算する。
3. サーバーが `<nsid>/<rkey>` をキーとして MST を構築する。
4. サーバーが未署名 commit を作り、そのバイト列を管理画面に返す。
5. 管理画面がパスキー認証を行い、PRF 拡張の出力から署名鍵を導いて、未署名 commit に署名する。
6. 管理画面が署名をサーバーに送る。
7. サーバーが署名済み commit ブロックを作る。
8. サーバーが `out/` をクリアし、全ブロックと `root` を書き出す。
9. Firehose に `#commit` を流す。

---

## 7. 署名鍵 (パスキー PRF)

- 曲線は secp256r1。
- パスキーの PRF 拡張で得た 32 バイトを HKDF に通して秘密鍵を導く。導出も署名もブラウザ内で行う。
- 対応する公開鍵 (Multikey) を、DID Document の `verificationMethod` に設定する。

---

## 8. PDS (Read API)

- `out/` を読み、XRPC で配信する。blob だけは `repo/blobs/` から配信する。

| エンドポイント                      | 内容                                                           |
| ----------------------------------- | -------------------------------------------------------------- |
| `com.atproto.server.describeServer` | `did`, `availableUserDomains: []`                              |
| `com.atproto.repo.describeRepo`     | handle, did, didDoc, collections, `handleIsCorrect`            |
| `com.atproto.repo.getRecord`        | `{uri, cid, value}`                                            |
| `com.atproto.repo.listRecords`      | Collection 内の Record を MST 順に返す (`limit` 指定、既定 50) |
| `com.atproto.sync.getRepo`          | `out/` の全ブロックを CAR で返す (root は commit CID)          |
| `com.atproto.sync.getLatestCommit`  | `{cid, rev}`                                                   |
| `com.atproto.sync.getRepoStatus`    | `{did, active: true, rev}`                                     |
| `com.atproto.sync.listRepos`        | 自リポジトリ 1 件 (did, head, rev, active)                     |
| `com.atproto.sync.getRecord`        | commit、MST ノード、Record を含む証明 CAR                      |
| `com.atproto.sync.getBlocks`        | 指定 CID のブロックを CAR で返す                               |
| `com.atproto.sync.getBlob`          | `repo/blobs/<cid>` を返す。Content-Type は中身から判定する     |
| `com.atproto.sync.listBlobs`        | blob の CID 一覧 (`limit`, `cursor`)                           |
| `com.atproto.sync.subscribeRepos`   | 9 章を参照                                                     |

- 自リポジトリ以外の DID を指定された場合は `RepoNotFound` を返す。

---

## 9. Firehose と Relay

### 9.1 subscribeRepos

- seq は、現在時刻 (ms) と直前の seq + 1 のうち大きいほうを採番する。
- 直近 100 件のフレームをメモリに保持する。

**`#commit`**
build が成功したときに流す。

| フィールド     | 内容                                                        |
| -------------- | ----------------------------------------------------------- |
| `seq`, `time`  | 採番値、発行時刻                                            |
| `did`, `repo`  | 自リポジトリの DID                                          |
| `rev`, `since` | 新しい rev、直前の rev                                      |
| `commit`       | 新しい commit の CID                                        |
| `blocks`       | 直前の `out/` になかったブロックをまとめた CAR              |
| `ops`          | 各変更の action (create / update / delete), path, cid, prev |
| `prevData`     | 直前の commit の data CID                                   |

**`#sync`**
保持範囲より古い cursor で接続されたときに流す。commit ブロックだけを入れた CAR を添える。

**cursor の扱い**

- 保持範囲内なら、それより後のフレームを再送する。
- 最新の seq より新しければ、`FutureCursor` エラーを返して切断する。

### 9.2 Relay

- 管理画面に Relay の一覧を持ち、Relay ごとに有効と無効を切り替えられるようにする。
- 有効な Relay には、`POST https://<relay>/xrpc/com.atproto.sync.requestCrawl` に `{"hostname": "<PDS のホスト名>"}` を送る。
- 送るタイミングは次の 2 つ。
  - PDS の起動時
  - 指定した間隔ごと (既定 15 分)
