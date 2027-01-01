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

package domain

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	// MultiLinkModeOneToN evaluates 1 Transmitter -> N Receivers (Multicast / Broadcast).
	MultiLinkModeOneToN = "1_to_n"
	// MultiLinkModeNToOne evaluates N Transmitters -> 1 Receiver (Centralized Watch / Base RX).
	MultiLinkModeNToOne = "n_to_1"

	multicastMinRelPct = 35
	multicastMinSNRDB  = -12.0
)

// MultiLinkPeerResult holds propagation quality for one peer in a 1:N or N:1 topology.
type MultiLinkPeerResult struct {
	PeerCallsign       string  `json:"peer_callsign"`
	PeerGrid           string  `json:"peer_grid"`
	PeerLat            float64 `json:"peer_lat"`
	PeerLon            float64 `json:"peer_lon"`
	PeerPowerW         float64 `json:"peer_power_w"`
	PeerAntenna        string  `json:"peer_antenna"`
	PeerSpeedKmh       float64 `json:"peer_speed_kmh"`
	DistanceKM         float64 `json:"distance_km"`
	BearingDeg         float64 `json:"bearing_deg"`
	TargetZone         string  `json:"target_zone"`
	CurrentBand        string  `json:"current_band"`
	ReliabilityPct     int     `json:"reliability_pct"`
	SNR                float64 `json:"snr"`
	CNdB               float64 `json:"cn_db"`
	FieldStrengthDBuV  float64 `json:"field_strength_dbuvm"`
	SMeter             string  `json:"s_meter"`
	EstThroughputKbps  float64 `json:"est_throughput_kbps,omitempty"`
	InFootprint        bool    `json:"in_footprint"`
	Reachable          bool    `json:"reachable"`
	BestBand           string  `json:"best_band"`
	BestFreqMHz        float64 `json:"best_freq_mhz"`
	BestReliabilityPct int     `json:"best_reliability_pct"`
	BestSNR            float64 `json:"best_snr"`
}

// MultiBandReachSummary aggregates reachability across all N peers for a single HF band.
type MultiBandReachSummary struct {
	Band              string  `json:"band"`
	FreqMHz           float64 `json:"freq_mhz"`
	ReachableCount    int     `json:"reachable_count"`
	TotalCount        int     `json:"total_count"`
	ReachRatePct      int     `json:"reach_rate_pct"`
	MinSNR            float64 `json:"min_snr"`
	AvgSNR            float64 `json:"avg_snr"`
	MinReliabilityPct int     `json:"min_reliability_pct"`
	MinThroughputKbps float64 `json:"min_throughput_kbps,omitempty"`
	Recommended       bool    `json:"recommended"`
}

// MultiStationEvalResult summarizes 1:N (Multicast/Broadcast) or N:1 (Base RX) link quality.
type MultiStationEvalResult struct {
	Mode                 string                  `json:"mode"`
	AnchorCallsign       string                  `json:"anchor_callsign"`
	AnchorGrid           string                  `json:"anchor_grid"`
	AnchorLat            float64                 `json:"anchor_lat"`
	AnchorLon            float64                 `json:"anchor_lon"`
	CurrentBand          string                  `json:"current_band"`
	CurrentFreqKHz       float64                 `json:"current_freq_khz"`
	BandwidthHz          float64                 `json:"bandwidth_hz"`
	ReachableCount       int                     `json:"reachable_count"`
	CoveredCount         int                     `json:"covered_count"`
	TotalCount           int                     `json:"total_count"`
	ReachRatePct         int                     `json:"reach_rate_pct"`
	AllCovered           bool                    `json:"all_covered"`
	CoveredCalls         []string                `json:"covered_calls"`
	UncoveredCalls       []string                `json:"uncovered_calls"`
	MinSNR               float64                 `json:"min_snr"`
	MinThroughputKbps    float64                 `json:"min_throughput_kbps,omitempty"`
	BestCommonBand       string                  `json:"best_common_band"`
	BestCommonFreqMHz    float64                 `json:"best_common_freq_mhz"`
	BestCommonReachCount int                     `json:"best_common_reach_count"`
	BestCommonMinSNR     float64                 `json:"best_common_min_snr"`
	Peers                []MultiLinkPeerResult   `json:"peers"`
	BandSummaries        []MultiBandReachSummary `json:"band_summaries"`
}

// StationReachabilityResult answers both key 1-station questions in a single API call:
//   - Outbound (1 TX -> N RX): Are all target receivers inside this station's coverage footprint?
//   - Inbound  (N TX -> 1 RX): Is this station inside all transmitting stations' footprints?
type StationReachabilityResult struct {
	StationCallsign string                 `json:"station_callsign"`
	StationGrid     string                 `json:"station_grid"`
	CurrentBand     string                 `json:"current_band"`
	CurrentFreqKHz  float64                `json:"current_freq_khz"`
	Outbound        MultiStationEvalResult `json:"outbound"`
	Inbound         MultiStationEvalResult `json:"inbound"`
}

// NormalizeMultiLinkMode normalizes a multi-station topology mode.
func NormalizeMultiLinkMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case MultiLinkModeNToOne, "nto1", "rx", "watch", "converge":
		return MultiLinkModeNToOne
	default:
		return MultiLinkModeOneToN
	}
}

// EvaluateMultiStationLinks evaluates either:
//   - 1_to_n (Multicast / Broadcast): anchor transmits to all peers.
//   - n_to_1 (Centralized RX / Watch): all peers transmit to anchor.
func EvaluateMultiStationLinks(
	mode string,
	anchor MobileStation,
	peers []MobileStation,
	sw SpaceWeather,
	modelVersion string,
	now time.Time,
) (MultiStationEvalResult, error) {
	normMode := NormalizeMultiLinkMode(mode)
	if anchor.Lat == 0 && anchor.Lon == 0 && anchor.Grid != "" {
		if lat, lon, err := GridToLatLon(anchor.Grid); err == nil {
			anchor.Lat = lat
			anchor.Lon = lon
		}
	}
	if anchor.Grid == "" {
		anchor.Grid = LatLonToGrid(anchor.Lat, anchor.Lon, 6)
	}
	if anchor.Callsign == "" {
		anchor.Callsign = "ANCHOR"
	}
	freqKHz := anchor.FreqKHz
	if freqKHz <= 0 {
		freqKHz = 7074.0
	}
	curBand := FreqToBand(freqKHz)
	if curBand == "" || curBand == "unknown" {
		curBand = "40m"
	}
	bwHz := anchor.BandwidthHz
	if bwHz <= 0 {
		bwHz = BandwidthForMode(anchor.Mode)
	}

	out := MultiStationEvalResult{
		Mode:           normMode,
		AnchorCallsign: anchor.Callsign,
		AnchorGrid:     anchor.Grid,
		AnchorLat:      math.Round(anchor.Lat*10000) / 10000,
		AnchorLon:      math.Round(anchor.Lon*10000) / 10000,
		CurrentBand:    curBand,
		CurrentFreqKHz: freqKHz,
		BandwidthHz:    bwHz,
		Peers:          make([]MultiLinkPeerResult, 0, len(peers)),
	}
	if len(peers) == 0 {
		return out, nil
	}

	type bandAcc struct {
		band     string
		freqMHz  float64
		reach    int
		minSNR   float64
		sumSNR   float64
		minRel   int
		minKbps  float64
		seenPeer bool
	}
	bandOrder := make([]string, 0, len(hfBands))
	bandMap := make(map[string]*bandAcc, len(hfBands))
	for _, b := range hfBands {
		bandOrder = append(bandOrder, b.Name)
		bandMap[b.Name] = &bandAcc{
			band:    b.Name,
			freqMHz: b.CenterMHz,
			minSNR:  999.0,
			minRel:  100,
			minKbps: 1e9,
		}
	}

	curMinSNR := 999.0
	curMinKbps := 1e9

	for _, peer := range peers {
		if peer.Lat == 0 && peer.Lon == 0 && peer.Grid != "" {
			if lat, lon, err := GridToLatLon(peer.Grid); err == nil {
				peer.Lat = lat
				peer.Lon = lon
			}
		}
		if peer.Grid == "" {
			peer.Grid = LatLonToGrid(peer.Lat, peer.Lon, 6)
		}

		tx := anchor
		rx := peer
		if normMode == MultiLinkModeNToOne {
			tx = peer
			rx = anchor
		}
		pW := tx.PowerW
		if pW <= 0 {
			pW = 50
		}
		hM := tx.AntennaHeightM
		if hM <= 0 {
			hM = defaultAntennaHeightM
		}
		ant := tx.Antenna
		if ant == "" {
			ant = "dipole"
		}
		txBW := tx.BandwidthHz
		if txBW <= 0 {
			txBW = bwHz
		}

		txGridArg := tx.Grid
		if tx.Lat != 0 || tx.Lon != 0 {
			txGridArg = ""
		}
		rxGridArg := rx.Grid
		if rx.Lat != 0 || rx.Lon != 0 {
			rxGridArg = ""
		}

		res, err := EvaluatePropagation(PredictionRequest{
			TXGrid:         txGridArg,
			TXLat:          tx.Lat,
			TXLon:          tx.Lon,
			RXGrid:         rxGridArg,
			RXLat:          rx.Lat,
			RXLon:          rx.Lon,
			PowerW:         pW,
			Antenna:        ant,
			AntennaHeightM: hM,
			AttenuationDB:  tx.AttenuationDB,
			BandwidthHz:    txBW,
			Time:           now,
		}, sw, modelVersion, now)
		if err != nil {
			return MultiStationEvalResult{}, fmt.Errorf("evaluate peer %s: %w", peer.Callsign, err)
		}

		cov, _ := EvaluateMobileCoverage(MobileCoverageRequest{
			Grid:           txGridArg,
			Lat:            tx.Lat,
			Lon:            tx.Lon,
			FreqKHz:        freqKHz,
			PowerW:         pW,
			Antenna:        ant,
			AntennaHeightM: hM,
			AttenuationDB:  tx.AttenuationDB,
			BandwidthHz:    txBW,
			Time:           now,
		}, sw, modelVersion, now)
		bandCovByName := make(map[string]BandCoverageSummary, len(cov.BandCoverages))
		for _, bc := range cov.BandCoverages {
			bandCovByName[bc.Band] = bc
		}

		bestBand := res.Bands[0]
		curPred := res.Bands[0]
		foundCur := false
		for _, bp := range res.Bands {
			bpSNR := bp.SNR
			bpRel := bp.ReliabilityPct
			bpKbps := bp.EstThroughputKbps
			bpInFootprint := true
			if bc, ok := bandCovByName[bp.Band]; ok {
				bZone := classifyTargetZone(res.DistanceKM, ConcentricPropagationZones{
					GroundWaveKM:    bc.GroundWaveKM,
					SkipZoneOuterKM: bc.SkipZoneOuterKM,
					OneHopOuterKM:   bc.OneHopOuterKM,
					TwoHopOuterKM:   bc.TwoHopOuterKM,
					NVISActive:      bc.NVISActive,
				})
				bpInFootprint = bZone == "ground" || bZone == "1hop" || bZone == "2hop"
				switch bZone {
				case "ground":
					frac := res.DistanceKM / math.Max(1.0, bc.GroundWaveKM)
					gwSNR := math.Max(bc.SNR, 18.0-frac*16.0)
					if gwSNR > bpSNR {
						bpSNR = math.Round(gwSNR*10) / 10
						bpRel = int(math.Round(math.Max(65.0, math.Min(98.0, 95.0-frac*25.0))))
						bpKbps = estimateHFIPThroughputKbps(txBW, bpSNR, true)
					}
				case "skip":
					bpSNR = math.Min(bpSNR, -24.0)
					bpRel = min(bpRel, 10)
					bpKbps = 0
				}
			}

			if bpRel > bestBand.ReliabilityPct ||
				(bpRel == bestBand.ReliabilityPct && bpSNR > bestBand.SNR) {
				bestBand = bp
				bestBand.ReliabilityPct = bpRel
				bestBand.SNR = bpSNR
			}
			if bp.Band == curBand {
				curPred = bp
				foundCur = true
			}

			if acc, ok := bandMap[bp.Band]; ok {
				acc.seenPeer = true
				acc.sumSNR += bpSNR
				if bpSNR < acc.minSNR {
					acc.minSNR = bpSNR
				}
				if bpRel < acc.minRel {
					acc.minRel = bpRel
				}
				if bpKbps < acc.minKbps {
					acc.minKbps = bpKbps
				}
				if bpInFootprint && (bpRel >= multicastMinRelPct || bpSNR >= multicastMinSNRDB) {
					acc.reach++
				}
			}
		}
		if !foundCur {
			curPred = bestBand
		}

		tZone := classifyTargetZone(res.DistanceKM, cov.Zones)
		inFootprint := tZone == "ground" || tZone == "1hop" || tZone == "2hop"

		// Reconcile ground-wave and skip-zone physics with the concentric coverage map HUD:
		// Within ground-wave radius, direct ground-wave propagation succeeds even when skywave MUF is below freq.
		effSNR := curPred.SNR
		effCN := curPred.CNdB
		effField := curPred.FieldStrengthDBuVm
		effSMeter := curPred.SMeter
		effRel := curPred.ReliabilityPct
		effKbps := curPred.EstThroughputKbps

		switch tZone {
		case "ground":
			frac := res.DistanceKM / math.Max(1.0, cov.Zones.GroundWaveKM)
			gwSNR := math.Max(cov.Zones.EstOneHopSNR, 18.0-frac*16.0)
			if gwSNR > effSNR {
				effSNR = math.Round(gwSNR*10) / 10
				effCN = math.Round((gwSNR+3.0)*10) / 10
				effField = math.Round((cov.Zones.EstOneHopFieldDBu+(1.0-frac)*18.0)*10) / 10
				rxDBm := effField - fieldStrengthIsoConstDB - fieldStrengthFreqFactor*math.Log10(math.Max(1.0, curPred.FreqMHz))
				effSMeter = FormatSMeter(rxDBm)
				effRel = int(math.Round(math.Max(65.0, math.Min(98.0, 95.0-frac*25.0))))
				if cov.Zones.EstOneHopKbps > 0 {
					effKbps = math.Round((cov.Zones.EstOneHopKbps*(1.2-0.2*frac))*10) / 10
				} else if txBW > 0 {
					effKbps = estimateHFIPThroughputKbps(txBW, effSNR, true)
				}
			}
		case "skip":
			effSNR = math.Min(effSNR, -24.0)
			effCN = math.Min(effCN, -21.0)
			effRel = min(effRel, 10)
			effKbps = 0
		}

		reachable := inFootprint && (effRel >= multicastMinRelPct || effSNR >= multicastMinSNRDB)
		if reachable {
			out.ReachableCount++
		}
		if inFootprint && reachable {
			out.CoveredCount++
			out.CoveredCalls = append(out.CoveredCalls, peer.Callsign)
		} else {
			out.UncoveredCalls = append(out.UncoveredCalls, peer.Callsign)
		}
		if effSNR < curMinSNR {
			curMinSNR = effSNR
		}
		if effKbps < curMinKbps {
			curMinKbps = effKbps
		}

		out.Peers = append(out.Peers, MultiLinkPeerResult{
			PeerCallsign:       peer.Callsign,
			PeerGrid:           peer.Grid,
			PeerLat:            peer.Lat,
			PeerLon:            peer.Lon,
			PeerPowerW:         peer.PowerW,
			PeerAntenna:        peer.Antenna,
			PeerSpeedKmh:       peer.SpeedKmh,
			DistanceKM:         res.DistanceKM,
			BearingDeg:         res.BearingDeg,
			TargetZone:         tZone,
			CurrentBand:        curPred.Band,
			ReliabilityPct:     effRel,
			SNR:                effSNR,
			CNdB:               effCN,
			FieldStrengthDBuV:  effField,
			SMeter:             effSMeter,
			EstThroughputKbps:  effKbps,
			InFootprint:        inFootprint,
			Reachable:          reachable,
			BestBand:           bestBand.Band,
			BestFreqMHz:        bestBand.FreqMHz,
			BestReliabilityPct: bestBand.ReliabilityPct,
			BestSNR:            bestBand.SNR,
		})
	}

	out.TotalCount = len(out.Peers)
	if out.TotalCount > 0 {
		out.ReachRatePct = int(math.Round(float64(out.ReachableCount) * 100.0 / float64(out.TotalCount)))
		out.AllCovered = out.CoveredCount == out.TotalCount
		out.MinSNR = math.Round(curMinSNR*10) / 10
		if curMinKbps < 1e8 {
			out.MinThroughputKbps = math.Round(curMinKbps*10) / 10
		}
	}

	out.BandSummaries = make([]MultiBandReachSummary, 0, len(bandOrder))
	bestIdx := -1
	for _, bName := range bandOrder {
		acc := bandMap[bName]
		if !acc.seenPeer {
			continue
		}
		rate := int(math.Round(float64(acc.reach) * 100.0 / float64(out.TotalCount)))
		minKbps := 0.0
		if acc.minKbps < 1e8 {
			minKbps = math.Round(acc.minKbps*10) / 10
		}
		summary := MultiBandReachSummary{
			Band:              acc.band,
			FreqMHz:           acc.freqMHz,
			ReachableCount:    acc.reach,
			TotalCount:        out.TotalCount,
			ReachRatePct:      rate,
			MinSNR:            math.Round(acc.minSNR*10) / 10,
			AvgSNR:            math.Round((acc.sumSNR/float64(out.TotalCount))*10) / 10,
			MinReliabilityPct: acc.minRel,
			MinThroughputKbps: minKbps,
		}
		out.BandSummaries = append(out.BandSummaries, summary)
		idx := len(out.BandSummaries) - 1
		if bestIdx < 0 ||
			summary.ReachableCount > out.BandSummaries[bestIdx].ReachableCount ||
			(summary.ReachableCount == out.BandSummaries[bestIdx].ReachableCount && summary.MinSNR > out.BandSummaries[bestIdx].MinSNR) {
			bestIdx = idx
		}
	}

	if bestIdx >= 0 {
		out.BandSummaries[bestIdx].Recommended = true
		best := out.BandSummaries[bestIdx]
		out.BestCommonBand = best.Band
		out.BestCommonFreqMHz = best.FreqMHz
		out.BestCommonReachCount = best.ReachableCount
		out.BestCommonMinSNR = best.MinSNR
	}

	return out, nil
}

// EvaluateStationReachability computes both Outbound (1->N footprint inclusion)
// and Inbound (N->1 local reception inclusion) for a single anchor station.
func EvaluateStationReachability(
	station MobileStation,
	peers []MobileStation,
	sw SpaceWeather,
	modelVersion string,
	now time.Time,
) (StationReachabilityResult, error) {
	outbound, err := EvaluateMultiStationLinks(MultiLinkModeOneToN, station, peers, sw, modelVersion, now)
	if err != nil {
		return StationReachabilityResult{}, fmt.Errorf("outbound reachability: %w", err)
	}
	inbound, err := EvaluateMultiStationLinks(MultiLinkModeNToOne, station, peers, sw, modelVersion, now)
	if err != nil {
		return StationReachabilityResult{}, fmt.Errorf("inbound reachability: %w", err)
	}
	return StationReachabilityResult{
		StationCallsign: outbound.AnchorCallsign,
		StationGrid:     outbound.AnchorGrid,
		CurrentBand:     outbound.CurrentBand,
		CurrentFreqKHz:  outbound.CurrentFreqKHz,
		Outbound:        outbound,
		Inbound:         inbound,
	}, nil
}
