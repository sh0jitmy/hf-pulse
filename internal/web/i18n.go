// Copyright 2026 hf-pulse Contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// Author: sh0jitmy

package web

import (
	"net/http"
	"strings"
)

const (
	LangEN         = "en"
	LangJA         = "ja"
	langCookieName = "hf_pulse_lang"
)

// NormalizeLang validates and normalizes a language code to a supported locale ("en" or "ja").
func NormalizeLang(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(s, "ja") {
		return LangJA
	}
	return LangEN
}

// DetectLang resolves the user's preferred UI language from query parameter (?lang=),
// cookie (hf_pulse_lang), or Accept-Language header, defaulting to English ("en").
func DetectLang(r *http.Request) string {
	if r == nil {
		return LangEN
	}
	if q := strings.TrimSpace(r.URL.Query().Get("lang")); q != "" {
		return NormalizeLang(q)
	}
	if c, err := r.Cookie(langCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		return NormalizeLang(c.Value)
	}
	if al := strings.ToLower(r.Header.Get("Accept-Language")); strings.Contains(al, "ja") {
		// Only auto-select Japanese if "ja" appears before "en" or "en" is absent.
		jaIdx := strings.Index(al, "ja")
		enIdx := strings.Index(al, "en")
		if enIdx < 0 || jaIdx < enIdx {
			return LangJA
		}
	}
	return LangEN
}

// Translate looks up a localized UI string for lang and key, falling back to English.
func Translate(lang, key string) string {
	l := NormalizeLang(lang)
	if dict, ok := translations[l]; ok {
		if val, found := dict[key]; found {
			return val
		}
	}
	if val, found := translations[LangEN][key]; found {
		return val
	}
	return key
}

var translations = map[string]map[string]string{
	LangEN: {
		"page_title":              "HF Propagation & Live Band Radar",
		"predict_24h":             "Predict 24h",
		"search_placeholder":      "Callsign / Grid / kHz",
		"all_bands":               "All Bands",
		"all_modes":               "All Modes",
		"search_btn":              "Search",
		"map_dark":                "Dark Vector (Natural Earth)",
		"map_light":               "Light Vector (Natural Earth)",
		"map_custom":              "Custom Tile Layer",
		"layers_title":            "Layers",
		"layer_zones":             "HF Concentric Zones",
		"layer_beacons":           "HF Broadcasts & Beacons",
		"layer_links":             "Observed Links (↔)",
		"layer_halos":             "Reception Density",
		"layer_terminator":        "Solar Greyline",
		"layer_grid":              "Maidenhead Grid",
		"layer_nodes":             "SDR / WebSDR Nodes",
		"layer_mobiles":           "Stations (Fixed / Mobile)",
		"layer_local":             "Local RF Presence",
		"drag_pins_hint":          "Right-click map to add station",
		"inspector_title":         "Signal & Node Inspector",
		"close_btn":               "Close",
		"inspector_empty":         "Click any HF reception link or SDR/WebSDR receiver on the map, or search by callsign/frequency.",
		"tab_voacap":              "24h Propagation Chart (Band × UTC)",
		"tab_mobile":              "Station Coverage (Fixed / Mobile)",
		"tab_websdr":              "HF Band Activity & SDR Receivers",
		"tab_solar":               "Solar History & SSN Forecast",
		"dock_hint":               "HF skywave is omnidirectional/concentric (Ground → Skip → 1-hop/2-hop).",
		"minimize_btn":            "Minimize",
		"loading_voacap":          "Loading 24-hour propagation chart...",
		"loading_mobile":          "Loading mobile station RF simulator...",
		"loading_websdr":          "Loading HF band activity & SDR receiver directory...",
		"loading_solar":           "Loading 11-year Solar Cycle SSN/SFI history and forecast...",
		"optimal_now":             "Optimal Now",
		"best_24h":                "Best 24h",
		"solar_algo_label":        "Algorithm",
		"mobile_sim_title":        "Station Coverage Simulator (Fixed 0 km/h / Mobile >0 km/h)",
		"mobile_click_map_hint":   "Right-click any point on map to place station",
		"mobile_callsign":         "Callsign",
		"mobile_freq_khz":         "Freq (kHz)",
		"mobile_power_w":          "Power (W)",
		"mobile_antenna":          "Antenna",
		"mobile_height_m":         "Height (m)",
		"mobile_atten_db":         "Atten (dB)",
		"mobile_heading_deg":      "Heading (°)",
		"mobile_speed_kmh":        "Speed (km/h)",
		"mobile_bw_mode":          "Channel BW / Mode",
		"mobile_run_sim":          "Update Coverage",
		"mobile_save_map":         "Add / Save to List",
		"mobile_list_title":       "Managed Stations (Fixed / Mobile)",
		"mobile_swap_dir":         "⇄ Swap TX/RX",
		"mobile_bidir_title":      "Bidirectional Link Check (Forward vs Reverse)",
		"mobile_asym_warn":        "Asymmetric / One-Way Link Warning",
		"mobile_power_advisor":    "TX Power Comparison (Click to Apply)",
		"mobile_antenna_advisor":  "Antenna Comparison (Click to Apply)",
		"cov_mode_label":          "Radiation:",
		"cov_mode_tx":             "Fwd TX",
		"cov_mode_rx":             "Rev TX (Partner)",
		"cov_mode_both":           "Both TX",
		"mobile_rx_quick_title":   "Partner (Rev TX) Quick RF Settings (No Swap Needed)",
		"mobile_save_rx":          "Save Partner",
		"mobile_automove_play":    "▶ Auto-Move",
		"mobile_automove_pause":   "⏸ Pause",
		"mobile_fwd_cov_summary":  "Fwd TX Coverage Footprint",
		"mobile_rev_cov_summary":  "Rev TX (Partner) Coverage Footprint",
		"mobile_coverage_summary": "Coverage Footprint",
		"mobile_range_optimal":    "Optimal Band by Target Distance (Click to Preview Coverage)",
		"cov_ground":              "Ground",
		"cov_skip":                "Skip",
		"cov_1hop":                "1-Hop",
		"cov_2hop":                "2-Hop",
		"mobile_band_table_title": "Band-by-Band Coverage Radii & HF-IP Throughput (Click Row)",
		"legend_strong":           "Strong",
		"legend_good":             "Good",
		"legend_marginal":         "Marginal",
		"legend_weak":             "Weak",
		"legend_closed":           "Closed",
		"band_mhz":                "Band (MHz)",
		"live_band_activity":      "Live HF Band Activity",
		"click_filter_map":        "Click to Filter Map",
		"quiet":                   "quiet",
		"active_sdr_receivers":    "Active SDR Receivers (Non-Directional RX)",
		"no_sdr_nodes":            "No SDR/WebSDR receiver nodes registered yet. Push heartbeats from cmd/sdr-agent or enable opt-in WebSDR links.",
		"col_receiver":            "Receiver",
		"col_grid":                "Grid",
		"col_type":                "Type",
		"col_noise_floor":         "Noise Floor",
		"col_occupancy":           "Occupancy",
		"col_status":              "Status",
		"jp_broadcast_title":      "Japan HF Broadcast Schedules (EiBi / Custom CSV Import)",
		"jp_broadcast_builtin":    "Built-in: Radio NIKKEI 1/2 (Nagara), NHK World-Japan (Yamata), Shiokaze, JMA JMH.",
		"import_eibi_csv":         "Import EiBi / CSV",
		"solar_title":             "Sunspot Number (SSN) & SFI History + Forecast",
		"range_90d":               "90d",
		"range_1y":                "1y",
		"range_3y":                "3y",
		"range_11y":               "11y Cycle",
		"range_all":               "All",
		"solar_history_lbl":       "History",
		"solar_pts":               "pts",
		"solar_model":             "Model",
		"solar_observed_ssn":      "Observed SSN",
		"solar_forecast":          "Forecast",
		"solar_csv_title":         "On-Prem Historical CSV Import (date,sfi,ssn,k_index)",
		"solar_csv_btn":           "Import CSV & Re-Forecast",
		"solar_forecast_end":      "Forecast End",
		"path_not_found":          "No active link found for this path in the selected window.",
		"path_observed_title":     "Observed HF Propagation Link (Bidirectional)",
		"path_endpoints":          "Endpoints",
		"path_band_modes":         "Band / Modes",
		"path_source_types":       "Source Types",
		"path_observed_at":        "Observed At",
		"path_obs_age":            "Observation Age",
		"path_snr_stats":          "SNR (min / max / latest)",
		"path_report_count":       "Report Count",
		"path_stations":           "Reported Stations",
		"path_model_title":        "Model Estimate Comparison (source_type=model)",
		"path_est_snr":            "Estimated SNR",
		"path_est_muf":            "Estimated MUF",
		"path_confidence":         "Confidence",
		"path_model_ver":          "Model Version",
		"path_websdr_title":       "WebSDR Reference (Opt-in)",
		"path_websdr_listen":      "Listen on WebSDR Receiver ↗",
		"node_not_found":          "Receiver node not found.",
		"node_telemetry_title":    "Receiver Node Telemetry (Append)",
		"node_id":                 "Node ID",
		"node_source_type":        "Source Type",
		"node_grid":               "Grid Locator",
		"node_status":             "Status",
		"node_last_hb":            "Last Heartbeat",
		"node_noise_floor":        "Noise Floor",
		"node_occupancy":          "Band Occupancy",
		"node_clock_skew":         "Clock Skew Suspect",
		"node_websdr_link":        "WebSDR Link",
		"search_facts_title":      "Observed Facts",
		"search_query":            "Query",
		"search_activity":         "Activity",
		"search_no_spot":          "NO RECENT SPOT",
		"search_total_obs":        "Total Observations",
		"search_ttl":              "Freshness TTL",
		"search_degraded":         "Degraded",
		"search_spots_title":      "Observed Reception Spots (source_type=spot)",
		"search_sdr_title":        "On-Prem SDR Detections (source_type=sdr)",
		"search_local_title":      "Local RF Presence (Non-Directional)",
		"search_model_title":      "Model Estimate (source_type=model)",
		"search_path":             "Path",
		"predict_title":           "HF Propagation Predictor (source_type=model)",
		"predict_calc_btn":        "Calculate Propagation",
		"predict_dist_az":         "Distance / Bearing",
		"predict_space_wx":        "Space Weather",
		"col_band":                "Band",
		"col_conf":                "Conf",
		"col_delay":               "Delay",
		"col_state":               "State",
	},
	LangJA: {
		"page_title":              "HF 短波伝播予測 & ライブバンドレーダー",
		"predict_24h":             "24h 予測",
		"search_placeholder":      "コールサイン / Grid / kHz",
		"all_bands":               "全バンド",
		"all_modes":               "全モード",
		"search_btn":              "検索",
		"map_dark":                "ダーク地図 (Natural Earth)",
		"map_light":               "ライト地図 (Natural Earth)",
		"map_custom":              "カスタムタイル地図",
		"layers_title":            "表示レイヤー",
		"layer_zones":             "HF 同心円伝播ゾーン",
		"layer_beacons":           "HF 放送局・ビーコン",
		"layer_links":             "実測伝播リンク (↔)",
		"layer_halos":             "受信密度ヒートマップ",
		"layer_terminator":        "太陽グレーライン",
		"layer_grid":              "グリッドロケーター",
		"layer_nodes":             "SDR / WebSDR 受信局",
		"layer_mobiles":           "局 (固定 / 移動)",
		"layer_local":             "ローカルRF検知",
		"drag_pins_hint":          "地図右クリックで局を配置",
		"inspector_title":         "信号・受信局インスペクター",
		"close_btn":               "閉じる",
		"inspector_empty":         "地図上の HF リンク・放送局・SDR 受信局をクリックするか、コールサイン／周波数で検索してください。",
		"tab_voacap":              "24時間 伝播チャート (バンド × UTC)",
		"tab_mobile":              "局シミュレーター & 覆域 (固定/移動)",
		"tab_websdr":              "HF バンド状況 & SDR 受信局",
		"tab_solar":               "太陽黒点(SSN)履歴 & 予測",
		"dock_hint":               "HF電離層伝播は全方位の同心円状（地表波 → スキップ → 1ホップ / 2ホップ）です。",
		"minimize_btn":            "最小化",
		"loading_voacap":          "24時間伝播チャートを読み込み中...",
		"loading_mobile":          "移動局シミュレーターを読み込み中...",
		"loading_websdr":          "HFバンド活動・SDR受信局一覧を読み込み中...",
		"loading_solar":           "11年太陽周期 SSN/SFI 履歴と予測を読み込み中...",
		"optimal_now":             "現在最適バンド",
		"best_24h":                "24h最良",
		"solar_algo_label":        "予測アルゴリズム",
		"mobile_sim_title":        "局 覆域シミュレーター (速度 0=固定局 / >0=移動局)",
		"mobile_click_map_hint":   "地図上の任意の点を右クリックして局を配置",
		"mobile_callsign":         "コールサイン",
		"mobile_freq_khz":         "周波数 (kHz)",
		"mobile_power_w":          "電力 (W)",
		"mobile_antenna":          "アンテナ",
		"mobile_height_m":         "地上高 (m)",
		"mobile_atten_db":         "減衰 (dB)",
		"mobile_heading_deg":      "進行方向 (°)",
		"mobile_speed_kmh":        "速度 (km/h)",
		"mobile_bw_mode":          "帯域幅 / モード",
		"mobile_run_sim":          "覆域を更新",
		"mobile_save_map":         "リスト＆地図に保存",
		"mobile_list_title":       "登録・シミュレート中の局一覧 (固定 / 移動)",
		"mobile_swap_dir":         "⇄ 送受反転",
		"mobile_bidir_title":      "双方向リンク成立チェック (往路 vs 復路)",
		"mobile_asym_warn":        "片道・非対称リンク注意",
		"mobile_power_advisor":    "送信出力比較 (クリックで適用)",
		"mobile_antenna_advisor":  "アンテナ比較 (クリックで適用)",
		"cov_mode_label":          "輻射表示:",
		"cov_mode_tx":             "往路TXのみ",
		"cov_mode_rx":             "復路TX(相手局)のみ",
		"cov_mode_both":           "双方向TX 同時",
		"mobile_rx_quick_title":   "相手局 (復路TX) クイック設定（反転せずに調整可能）",
		"mobile_save_rx":          "相手局を保存",
		"mobile_automove_play":    "▶ 自動移動",
		"mobile_automove_pause":   "⏸ 一時停止",
		"mobile_fwd_cov_summary":  "往路TX 覆域 (カバレッジ) サマリー",
		"mobile_rev_cov_summary":  "復路TX (相手局) 覆域サマリー",
		"mobile_coverage_summary": "覆域 (カバレッジ) サマリー",
		"mobile_range_optimal":    "距離レンジ別の最適バンド（クリックで地図の覆域を切替）",
		"cov_ground":              "地表波",
		"cov_skip":                "スキップ帯",
		"cov_1hop":                "1ホップ",
		"cov_2hop":                "2ホップ",
		"mobile_band_table_title": "全バンド覆域比較 & HF-IP スループット（行クリックで覆域表示）",
		"legend_strong":           "強",
		"legend_good":             "良",
		"legend_marginal":         "やや弱",
		"legend_weak":             "弱",
		"legend_closed":           "不可",
		"band_mhz":                "バンド (MHz)",
		"live_band_activity":      "ライブ HF バンド活動",
		"click_filter_map":        "クリックで地図を絞込",
		"quiet":                   "静穏",
		"active_sdr_receivers":    "稼働中の SDR 受信局（無指向性RX）",
		"no_sdr_nodes":            "SDR/WebSDR 受信局が未登録です。cmd/sdr-agent から送信するか WebSDR リンクを有効にしてください。",
		"col_receiver":            "受信局",
		"col_grid":                "Grid",
		"col_type":                "種別",
		"col_noise_floor":         "ノイズフロア",
		"col_occupancy":           "占有率",
		"col_status":              "状態",
		"jp_broadcast_title":      "日本 HF 短波放送スケジュール (EiBi / カスタム CSV 取込)",
		"jp_broadcast_builtin":    "内蔵局: ラジオNIKKEI第1/第2(長柄), NHK World-Japan(八俣), しおかぜ, 気象庁JMH。",
		"import_eibi_csv":         "EiBi / CSV 取込",
		"solar_title":             "太陽黒点数 (SSN) & SFI 履歴・時系列予測",
		"range_90d":               "90日",
		"range_1y":                "1年",
		"range_3y":                "3年",
		"range_11y":               "11年周期",
		"range_all":               "全期間",
		"solar_history_lbl":       "履歴",
		"solar_pts":               "点",
		"solar_model":             "予測モデル",
		"solar_observed_ssn":      "実測 SSN",
		"solar_forecast":          "予測",
		"solar_csv_title":         "オンプレ過去データ CSV インポート (date,sfi,ssn,k_index)",
		"solar_csv_btn":           "CSV 取込 & 再予測",
		"solar_forecast_end":      "予測終端",
		"path_not_found":          "選択した時間窓内に該当パスのアクティブなリンクがありません。",
		"path_observed_title":     "実測 HF 伝播リンク（双方向）",
		"path_endpoints":          "拠点ペア",
		"path_band_modes":         "バンド / モード",
		"path_source_types":       "データソース種別",
		"path_observed_at":        "観測時刻",
		"path_obs_age":            "経過時間",
		"path_snr_stats":          "SNR (最小 / 最大 / 最新)",
		"path_report_count":       "レポート件数",
		"path_stations":           "報告局",
		"path_model_title":        "伝播モデル推定値との比較 (source_type=model)",
		"path_est_snr":            "推定 SNR",
		"path_est_muf":            "推定 MUF",
		"path_confidence":         "信頼度",
		"path_model_ver":          "モデルバージョン",
		"path_websdr_title":       "WebSDR 参照リンク（オプトイン）",
		"path_websdr_listen":      "WebSDR 受信機で聴く ↗",
		"node_not_found":          "受信ノードが見つかりません。",
		"node_telemetry_title":    "受信ノード テレメトリ (Append)",
		"node_id":                 "ノード ID",
		"node_source_type":        "ソース種別",
		"node_grid":               "グリッドロケーター",
		"node_status":             "稼働状態",
		"node_last_hb":            "最終ハートビート",
		"node_noise_floor":        "ノイズフロア",
		"node_occupancy":          "帯域占有率",
		"node_clock_skew":         "時刻ズレ疑い",
		"node_websdr_link":        "WebSDR リンク",
		"search_facts_title":      "実測ファクト",
		"search_query":            "検索クエリ",
		"search_activity":         "送信状況",
		"search_no_spot":          "直近スポットなし",
		"search_total_obs":        "総観測件数",
		"search_ttl":              "鮮度 TTL",
		"search_degraded":         "縮退状態",
		"search_spots_title":      "外部スポット実測 (source_type=spot)",
		"search_sdr_title":        "オンプレ SDR 検知 (source_type=sdr)",
		"search_local_title":      "ローカル RF 検知（無指向性）",
		"search_model_title":      "伝播モデル推定 (source_type=model)",
		"search_path":             "パス",
		"predict_title":           "HF 伝播予測 (source_type=model)",
		"predict_calc_btn":        "伝播を計算",
		"predict_dist_az":         "距離 / 方位角",
		"predict_space_wx":        "宇宙天気",
		"col_band":                "バンド",
		"col_conf":                "信頼度",
		"col_delay":               "遅延",
		"col_state":               "開閉",
	},
}
