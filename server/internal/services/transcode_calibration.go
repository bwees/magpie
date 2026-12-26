package services

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"magpie/internal/domain"
)

// Calibrations lists every encoder's calibration, by encoder name.
func Calibrations() map[string]domain.EncoderCalibration {
	return maps.Clone(domain.Calibration.Encoders)
}

const (
	rateControlArg   = "rc_mode"
	rateControlQVBR  = "QVBR"
	rateControlCQP   = "CQP"
	targetBitrateArg = "b:v"
	constantQPArg    = "qp"
	kbpsSuffix       = "k"
	// qsvTargetUnderCapKbps keeps a QSV target bitrate off the cap, since ffmpeg switches QSV to CBR when
	// b:v equals -maxrate.
	qsvTargetUnderCapKbps = 1
)

// qsvQualityEncoders run QSV's QVBR, which needs a b:v under -maxrate. Given -maxrate alone, QSV falls
// back to CQP and ignores both global_quality and the cap. With no cap it runs ICQ. av1_qsv waits for a
// device that encodes AV1.
var qsvQualityEncoders = []string{EncoderHEVCQSV}

// encoderArgs are the options for one encode: the encoder's fixed options plus its quality value for the
// preset, or the admin's override for that encoder.
func encoderArgs(encoder string, preset domain.TranscodePreset, overrides map[string]int, maxRateKbps int) (map[string]string, error) {
	cal, ok := domain.Calibration.Encoders[encoder]
	if !ok {
		return nil, fmt.Errorf("transcode: no calibration for encoder %s", encoder)
	}
	quality, ok := overrides[encoder]
	if !ok {
		quality, ok = cal.Presets[preset]
	}
	if !ok {
		return nil, fmt.Errorf("transcode: no %s calibration for preset %s", encoder, preset)
	}
	args := maps.Clone(cal.Args)
	args[cal.Quality.Arg] = strconv.Itoa(quality)
	switch {
	case args[rateControlArg] == rateControlQVBR:
		vaapiQVBR(args, cal.Quality.Arg, quality, maxRateKbps)
	case slices.Contains(qsvQualityEncoders, encoder) && maxRateKbps > 0:
		args[targetBitrateArg] = kbpsArg(maxRateKbps - qsvTargetUnderCapKbps)
	}
	return args, nil
}

// vaapiQVBR gives a VAAPI QVBR encode the target bitrate it won't open without. With no cap to aim at,
// the same quality value becomes a constant QP.
func vaapiQVBR(args map[string]string, qualityArg string, quality, maxRateKbps int) {
	if maxRateKbps > 0 {
		args[targetBitrateArg] = kbpsArg(maxRateKbps)
		return
	}
	delete(args, qualityArg)
	args[rateControlArg] = rateControlCQP
	args[constantQPArg] = strconv.Itoa(quality)
}

func kbpsArg(kbps int) string {
	return strconv.Itoa(kbps) + kbpsSuffix
}
