import {
  ALL_FORMATS,
  Conversion,
  Input,
  Mp4OutputFormat,
  Output,
  StreamTarget,
  UrlSource,
  WebMOutputFormat,
} from './mediabunny.mjs';

let pending = [];

function bridge() {
  return {
    job: async () => (await fetch('/bridge/job')).json(),
    sendChunk: (data, position) => {
      const p = fetch('/bridge/chunk?pos=' + encodeURIComponent(position), { method: 'POST', body: data });
      pending.push(p.catch(() => undefined));
    },
    progress: (ratio) => {
      void fetch('/bridge/progress?ratio=' + encodeURIComponent(ratio), { method: 'POST' });
    },
    finish: (message) => {
      Promise.all(pending).then(() =>
        fetch('/bridge/finish', { method: 'POST', body: message == null ? '' : String(message) }),
      );
    },
  };
}

// Losslessly remux the source keeping only its video tracks (audio tracks are
// discarded, packets are copied untouched — no decode/re-encode).
window.__mute = async () => {
  const api = bridge();
  try {
    const job = await api.job();
    const input = new Input({
      source: new UrlSource(location.origin + '/source?path=' + encodeURIComponent(job.path)),
      formats: ALL_FORMATS,
    });
    try {
      const videoTracks = await input.getVideoTracks();
      const audioTracks = await input.getAudioTracks();
      if (videoTracks.length === 0) {
        throw new Error('no video track in this file');
      }
      if (audioTracks.length === 0) {
        throw new Error('no audio track in this file — the video is already silent');
      }
      const format = job.container === 'webm' ? new WebMOutputFormat() : new Mp4OutputFormat({ fastStart: false });
      const writable = new WritableStream({
        write(chunk) {
          api.sendChunk(chunk.data, chunk.position);
        },
      });
      const output = new Output({ format, target: new StreamTarget(writable, { chunked: true }) });
      const conversionOptions = {
        input,
        output,
        tracks: 'all',
        copy: { mode: 'forced', shiftTolerance: Infinity },
        showWarnings: false,
      };
      if (job.discardAudio) {
        conversionOptions.audio = { discard: true };
      }
      if (job.trimEnd > job.trimStart) {
        conversionOptions.trim = { start: job.trimStart, end: job.trimEnd };
      }
      const conversion = await Conversion.init(conversionOptions);
      if (!conversion.isValid) {
        const problem = conversion.discardedTracks.find((entry) => entry.reason !== 'discarded_by_user');
        throw new Error(
          'cannot copy the video track into ' + job.container + ' without re-encoding' +
            (problem ? ' (' + problem.reason + ')' : '') +
            ' — try --container with the source container',
        );
      }
      conversion.onProgress = (ratio) => api.progress(ratio);
      await conversion.execute();
      await Promise.all(pending);
      pending = [];
      api.finish('');
    } finally {
      input.dispose();
    }
  } catch (err) {
    api.finish(err && err.message ? err.message : String(err));
  }
};
