package timeline

// Loudness of a decoded source, measured the way broadcast delivery measures it — ITU-R BS.1770-4 /
// EBU R128: gated programme loudness in LUFS, inter-sample true peak in dBTP, and the EBU Tech 3342
// loudness range in LU.
//
// The measurement itself runs in the audio page (audioLoudnessJS below), because only the page
// holds the decoded samples: K-weighting, 400 ms gating blocks and 4× oversampling read samples,
// not the RMS buckets `beats` works from. The Go side carries the report to callers unchanged.
// Same algorithm as the desktop timeline's `timeline/loudness.ts`, so both hosts agree on a number.

// LoudnessReport is the BS.1770 measurement of one decoded source. Nullable fields are null on
// silence (or a source shorter than one 400 ms block) — never 0, which is a valid loudness.
type LoudnessReport struct {
	Duration         float64  `json:"duration"`
	SampleRate       float64  `json:"sampleRate"`
	Channels         int      `json:"channels"`
	IntegratedLufs   *float64 `json:"integratedLufs"`
	MaxMomentaryLufs *float64 `json:"maxMomentaryLufs"`
	MaxShortTermLufs *float64 `json:"maxShortTermLufs"`
	LoudnessRangeLu  *float64 `json:"loudnessRangeLu"`
	TruePeakDbtp     *float64 `json:"truePeakDbtp"`
	SamplePeakDbfs   *float64 `json:"samplePeakDbfs"`
}

// audioLoudnessJS defines window.__measureLoudness(channels, sampleRate): the heavy part of the
// audio page, kept beside the Go type it fills. Pure arithmetic, no DOM.
const audioLoudnessJS = `
(function () {
  var LUFS_OFFSET = -0.691;
  var ABSOLUTE_GATE_LUFS = -70;
  var RELATIVE_GATE_LU = 10;
  var RANGE_GATE_LU = 20;
  var MOMENTARY_SECONDS = 0.4;
  var HOP_SECONDS = 0.1;
  var SHORT_TERM_SECONDS = 3;
  var OVERSAMPLE = 4;
  var TRUE_PEAK_HALF_TAPS =16;
  var TRUE_PEAK_BETA = 6;

  function round2(v) { return Math.round(v * 100) / 100; }
  function round3(v) { return Math.round(v * 1000) / 1000; }
  function toDb(amplitude) { return amplitude > 0 ? round2(20 * Math.log10(amplitude)) : null; }
  function loudnessOf(power) { return power > 0 ? LUFS_OFFSET + 10 * Math.log10(power) : -Infinity; }

  // BS.1770 K-weighting: the high-shelf "head" stage followed by the RLB high-pass, derived per
  // rate so every sample rate sits on the same analog curve (48 kHz reproduces the ITU table).
  function kWeighting(rate) {
    var shelfF0 = 1681.974450955533;
    var shelfGain = 3.999843853973347;
    var shelfQ = 0.7071752369554196;
    var k = Math.tan(Math.PI * shelfF0 / rate);
    var vh = Math.pow(10, shelfGain / 20);
    var vb = Math.pow(vh, 0.4996667741545416);
    var a0 = 1 + k / shelfQ + k * k;
    var shelf = {
      b0: (vh + vb * k / shelfQ + k * k) / a0,
      b1: 2 * (k * k - vh) / a0,
      b2: (vh - vb * k / shelfQ + k * k) / a0,
      a1: 2 * (k * k - 1) / a0,
      a2: (1 - k / shelfQ + k * k) / a0
    };
    var passF0 = 38.13547087602444;
    var passQ = 0.5003270373238773;
    var p = Math.tan(Math.PI * passF0 / rate);
    var d0 = 1 + p / passQ + p * p;
    var highpass = {
      b0: 1, b1: -2, b2: 1,
      a1: 2 * (p * p - 1) / d0,
      a2: (1 - p / passQ + p * p) / d0
    };
    return { shelf: shelf, highpass: highpass };
  }

  // Sum of squared K-weighted samples per hop for the first 'hops' hops of one channel.
  function hopEnergies(channel, filter, hop, hops) {
    var shelf = filter.shelf, highpass = filter.highpass;
    var out = new Float64Array(hops);
    var frames = Math.min(channel.length, hops * hop);
    var shelfA = 0, shelfB = 0, passA = 0, passB = 0;
    var bucket = 0, sum = 0, inBucket = 0;
    for (var i = 0; i < frames; i++) {
      var x = channel[i] || 0;
      var y1 = shelf.b0 * x + shelfA;
      shelfA = shelf.b1 * x - shelf.a1 * y1 + shelfB;
      shelfB = shelf.b2 * x - shelf.a2 * y1;
      var y2 = highpass.b0 * y1 + passA;
      passA = highpass.b1 * y1 - highpass.a1 * y2 + passB;
      passB = highpass.b2 * y1 - highpass.a2 * y2;
      sum += y2 * y2;
      inBucket += 1;
      if (inBucket === hop) {
        out[bucket++] = sum;
        sum = 0;
        inBucket = 0;
      }
    }
    return out;
  }

  function meanPower(powers, keep) {
    var sum = 0, count = 0;
    for (var i = 0; i < powers.length; i++) {
      if (!keep(i)) continue;
      sum += powers[i] || 0;
      count += 1;
    }
    return count > 0 ? sum / count : NaN;
  }

  function percentile(sorted, fraction) {
    if (sorted.length === 0) return NaN;
    if (sorted.length === 1) return sorted[0];
    var position = (sorted.length - 1) * fraction;
    var low = Math.floor(position);
    var high = Math.min(sorted.length - 1, low + 1);
    var weight = position - low;
    return sorted[low] + (sorted[high] - sorted[low]) * weight;
  }

  function besselI0(x) {
    var sum = 1, term = 1, half = x / 2;
    for (var k = 1; k < 50; k++) {
      term *= (half / k) * (half / k);
      sum += term;
      if (term < sum * 1e-12) break;
    }
    return sum;
  }

  var phasesCache = null;
  // Polyphase kernels for phases 1..OVERSAMPLE-1: Kaiser-windowed sinc, normalised to unity DC.
  function truePeakPhases() {
    if (phasesCache) return phasesCache;
    var half = TRUE_PEAK_HALF_TAPS;
    var reach = half * OVERSAMPLE;
    var norm = besselI0(TRUE_PEAK_BETA);
    var phases = [];
    for (var phase = 1; phase < OVERSAMPLE; phase++) {
      var taps = new Float64Array(half * 2 + 1);
      var sum = 0;
      for (var d = -half; d <= half; d++) {
        var offset = d * OVERSAMPLE + phase;
        if (Math.abs(offset) > reach) continue;
        var u = offset / OVERSAMPLE;
        var sinc = u === 0 ? 1 : Math.sin(Math.PI * u) / (Math.PI * u);
        var ratio = offset / reach;
        var win = besselI0(TRUE_PEAK_BETA * Math.sqrt(Math.max(0, 1 - ratio * ratio))) / norm;
        var value = sinc * win;
        taps[d + half] = value;
        sum += value;
      }
      if (sum !== 0) {
        for (var t = 0; t < taps.length; t++) taps[t] /= sum;
      }
      phases.push(taps);
    }
    phasesCache = phases;
    return phases;
  }

  function phasePeak(channel, taps, half) {
    var length = channel.length;
    var span = half * 2 + 1;
    var peak = 0;
    for (var n = 0; n < length; n++) {
      var y = 0;
      if (n >= half && n + half < length) {
        var base = n - half;
        for (var k = 0; k < span; k++) y += channel[base + k] * taps[k];
      } else {
        for (var j = 0; j < span; j++) {
          var index = n - half + j;
          if (index < 0 || index >= length) continue;
          y += channel[index] * taps[j];
        }
      }
      var magnitude = y < 0 ? -y : y;
      if (magnitude > peak) peak = magnitude;
    }
    return peak;
  }

  window.__measureLoudness = function (channels, sampleRate, fromSeconds, toSeconds) {
    var rate = isFinite(sampleRate) && sampleRate > 0 ? sampleRate : 0;
    var source = [];
    for (var c = 0; c < Math.min(2, channels.length); c++) {
      if (channels[c]) source.push(channels[c]);
    }
    var total = 0;
    for (var u = 0; u < source.length; u++) total = Math.max(total, source[u].length);
    // A window (optional) is cut from the decoded samples in seconds; 0/omitted means the ends.
    var fromSample = rate > 0 && fromSeconds > 0 ? Math.min(total, Math.round(fromSeconds * rate)) : 0;
    var toSample = rate > 0 && toSeconds > 0 ? Math.min(total, Math.round(toSeconds * rate)) : total;
    if (toSample < fromSample) toSample = fromSample;
    var used = [];
    for (var s0 = 0; s0 < source.length; s0++) used.push(source[s0].subarray(fromSample, toSample));
    var frames = toSample - fromSample;
    var duration = rate > 0 ? frames / rate : 0;
    var report = {
      duration: round3(duration),
      sampleRate: rate,
      channels: used.length,
      integratedLufs: null,
      maxMomentaryLufs: null,
      maxShortTermLufs: null,
      loudnessRangeLu: null,
      truePeakDbtp: null,
      samplePeakDbfs: null
    };
    if (!(rate > 0) || used.length === 0 || frames === 0) return report;

    // Peaks are read on the raw signal — true peak is not K-weighted.
    var samplePeak = 0;
    for (var a = 0; a < used.length; a++) {
      var data = used[a];
      for (var s = 0; s < data.length; s++) {
        var value = Math.abs(data[s]);
        if (value > samplePeak) samplePeak = value;
      }
    }
    var truePeak = samplePeak;
    var phases = truePeakPhases();
    for (var p = 0; p < phases.length; p++) {
      for (var ch = 0; ch < used.length; ch++) {
        var seen = phasePeak(used[ch], phases[p], TRUE_PEAK_HALF_TAPS);
        if (seen > truePeak) truePeak = seen;
      }
    }
    report.samplePeakDbfs = toDb(samplePeak);
    report.truePeakDbtp = toDb(truePeak);

    var hop = Math.max(1, Math.round(rate * HOP_SECONDS));
    var hops = Math.floor(frames / hop);
    var momentaryHops = 4;
    var shortTermHops = 30;
    if (hops < momentaryHops) return report;

    var filter = kWeighting(rate);
    var hopEnergy = new Float64Array(hops);
    for (var hc = 0; hc < used.length; hc++) {
      var energies = hopEnergies(used[hc], filter, hop, hops);
      for (var hi = 0; hi < hops; hi++) hopEnergy[hi] += energies[hi];
    }

    function windowPowers(windowHops) {
      var count = hops - windowHops + 1;
      var powers = new Float64Array(Math.max(0, count));
      if (count <= 0) return powers;
      var divisor = windowHops * hop;
      var running = 0;
      for (var i = 0; i < windowHops; i++) running += hopEnergy[i];
      powers[0] = running / divisor;
      for (var start = 1; start < count; start++) {
        running += hopEnergy[start + windowHops - 1] - hopEnergy[start - 1];
        powers[start] = running / divisor;
      }
      return powers;
    }

    // Programme loudness: absolute gate, then the relative gate on what survived.
    var momentary = windowPowers(momentaryHops);
    var maxMomentary = null;
    for (var mi = 0; mi < momentary.length; mi++) {
      var ml = loudnessOf(momentary[mi]);
      if (isFinite(ml) && (maxMomentary === null || ml > maxMomentary)) maxMomentary = ml;
    }
    var ungatedPower = meanPower(momentary, function (i) { return loudnessOf(momentary[i]) > ABSOLUTE_GATE_LUFS; });
    if (isFinite(ungatedPower)) {
      var threshold = Math.max(ABSOLUTE_GATE_LUFS, loudnessOf(ungatedPower) - RELATIVE_GATE_LU);
      var gatedPower = meanPower(momentary, function (i) { return loudnessOf(momentary[i]) > threshold; });
      if (isFinite(gatedPower)) report.integratedLufs = round2(loudnessOf(gatedPower));
    }
    if (maxMomentary !== null) report.maxMomentaryLufs = round2(maxMomentary);

    // Short-term windows: the loudest 3 s, and the gated 10th–95th percentile span (LRA).
    if (hops >= shortTermHops) {
      var shortTerm = windowPowers(shortTermHops);
      var values = [];
      var maxShort = null;
      for (var si = 0; si < shortTerm.length; si++) {
        var sl = loudnessOf(shortTerm[si]);
        if (!isFinite(sl)) continue;
        if (maxShort === null || sl > maxShort) maxShort = sl;
        if (sl > ABSOLUTE_GATE_LUFS) values.push(sl);
      }
      if (maxShort !== null) report.maxShortTermLufs = round2(maxShort);
      if (values.length > 0) {
        var stUngated = meanPower(shortTerm, function (i) { return loudnessOf(shortTerm[i]) > ABSOLUTE_GATE_LUFS; });
        var stThreshold = Math.max(ABSOLUTE_GATE_LUFS, loudnessOf(stUngated) - RANGE_GATE_LU);
        var kept = values.filter(function (l) { return l > stThreshold; });
        kept.sort(function (x, y) { return x - y; });
        if (kept.length > 0) {
          report.loudnessRangeLu = round2(percentile(kept, 0.95) - percentile(kept, 0.1));
        }
      }
    }
    return report;
  };
})();
`
