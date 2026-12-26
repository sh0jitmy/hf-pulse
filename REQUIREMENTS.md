# hf-pulse 要件適合チェックリスト (`REQUIREMENTS.md`)

## 📋 要件チェックリスト

### 1. 伝播推定（FR-PRED）
- [x] FR-PRED-01: Grid Locator / 緯度経度・日時・出力・アンテナからバンド別SNR・信頼度・MUF/LUF・マルチパス遅延を算出 (`internal/app/predict`)
- [x] FR-PRED-02: SFI/SSN/K-index/A-index/嵐警報の取得と、失敗時の直前値＋`stale: true` フォールバック
- [x] FR-PRED-03: 将来のキャリブレーション差し込み可能な `contract.Predictor` インターフェース維持

### 2. 送信状況・アクティビティ確認（FR-STATUS）
- [x] FR-STATUS-01: 直近N分以内のスポットに基づく送信状況判定 (`source_type="spot"`)
- [x] FR-STATUS-02: 事実 (`facts`: `spot`/`sdr`/`websdr`/`local_presence`) と推測 (`estimate`: `model`) の厳格分離
- [x] FR-STATUS-03: 短時間キャッシュ＋`singleflight` インフライト集約

### 3. データソース・コネクタ（FR-CONN）
- [x] FR-CONN-01: 全観測データの `domain.Observation` 正規化
- [x] FR-CONN-02: コネクタ設定（取得間隔、User-Agent、バックオフ、再配布可否、レート制限）の外出し
- [x] FR-CONN-03: WebSDR は既定無効（オプトイン）とし、参照リンクおよび単発オンデマンド確認に限定

### 4. Append拡張：自前SDR連携（FR-SDR）
- [x] FR-SDR-01: Outbound 接続（mTLS / Bearer トークン + RBAC）による `/v1/ingest/sdr` Push
- [x] FR-SDR-02: 回線断時の SQLite ローカル Outbox 保持と `(source_id, event_hash)` 冪等再送
- [x] FR-SDR-03: 未デコード・局所検出信号の `Local Presence` 別枠管理

### 5. 地図UI・LOD・ドロワー & 受け入れ基準
- [x] AC-01: 外部コネクタ停止時も `GET /v1/map/paths` が HTTP 200・`degraded: true`・直近推定値を返却
- [x] AC-02: 大圏航路の ±180° 日付変更線分割・極域対応、およびズーム別 LOD 上限キャップ
- [x] AC-03: `(source_id, event_hash)` 冪等性と `observed_at` 基準マージ（古いイベントで新しい状態を上書きしない）
- [x] AC-04: 既存スキーマ無変更で `source_type="sdr"` イベントを地図レイヤー・ノード一覧へ反映

## 📈 自己評価結果

- **達成要件数**: 16 / 16
- **適合率 (達成数/16)**: 100.00 %
