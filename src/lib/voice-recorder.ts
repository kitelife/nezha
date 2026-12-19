// Records microphone audio in the page and encodes it as a 16 kHz mono
// PCM16 WAV, the format both the cloud transcription endpoint and whisper-cli
// accept. Capture goes through Web Audio instead of MediaRecorder so the
// result is a WAV on every WebView rather than an mp4 the local engine would
// need ffmpeg to convert.

export interface Recording {
  wav: Uint8Array;
  durationMs: number;
}

export interface RecorderHandle {
  stop(): Promise<Recording>;
  cancel(): void;
}

export interface RecorderOptions {
  maxDurationMs: number;
  /** Receives an RMS level in 0..1 while recording, and 0 once it ends. */
  onLevel?: (level: number) => void;
  /** Fires when maxDurationMs elapses; the caller should call stop(). */
  onAutoStop?: () => void;
}

const TARGET_SAMPLE_RATE = 16000;
const PROCESSOR_BUFFER = 4096;

/** startRecording asks for the microphone and starts capturing. */
export async function startRecording(opts: RecorderOptions): Promise<RecorderHandle> {
  if (!navigator.mediaDevices?.getUserMedia) {
    throw new Error("当前环境不支持麦克风录音");
  }
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({
      audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true },
    });
  } catch (err) {
    throw microphoneError(err);
  }

  const audioWindow = window as typeof window & { webkitAudioContext?: typeof AudioContext };
  const AudioCtor = audioWindow.AudioContext ?? audioWindow.webkitAudioContext;
  if (!AudioCtor) {
    stopTracks(stream);
    throw new Error("当前环境不支持音频采集");
  }

  const context = new AudioCtor();
  let source: MediaStreamAudioSourceNode;
  let processor: ScriptProcessorNode;
  try {
    source = context.createMediaStreamSource(stream);
    processor = context.createScriptProcessor(PROCESSOR_BUFFER, 1, 1);
  } catch (err) {
    stopTracks(stream);
    void context.close().catch(() => undefined);
    throw new Error(`初始化录音失败：${errorText(err)}`);
  }
  // A muted sink keeps the processor pulling without echoing to speakers.
  const sink = context.createGain();
  sink.gain.value = 0;
  source.connect(processor);
  processor.connect(sink);
  sink.connect(context.destination);
  void context.resume().catch(() => undefined);

  const chunks: Float32Array[] = [];
  const startedAt = performance.now();
  let autoStop = 0;
  let finished: Promise<Recording> | null = null;

  const cleanup = () => {
    window.clearTimeout(autoStop);
    processor.onaudioprocess = null;
    for (const node of [source, processor, sink]) {
      try {
        node.disconnect();
      } catch {
        // Already disconnected.
      }
    }
    stopTracks(stream);
    void context.close().catch(() => undefined);
  };

  const finish = (): Delivery => {
    const total = chunks.reduce((sum, chunk) => sum + chunk.length, 0);
    const merged = new Float32Array(total);
    let offset = 0;
    for (const chunk of chunks) {
      merged.set(chunk, offset);
      offset += chunk.length;
    }
    chunks.length = 0;
    const wav = encodeWav(resample(merged, context.sampleRate, TARGET_SAMPLE_RATE));
    return { wav, durationMs: performance.now() - startedAt };
  };

  processor.onaudioprocess = (event) => {
    if (finished) return;
    const input = event.inputBuffer.getChannelData(0);
    chunks.push(new Float32Array(input));
    opts.onLevel?.(levelOf(input));
  };

  autoStop = window.setTimeout(() => {
    if (finished) return;
    opts.onAutoStop?.();
  }, opts.maxDurationMs);

  return {
    stop: () => {
      if (!finished) {
        opts.onLevel?.(0);
        const recording = finish();
        cleanup();
        finished = Promise.resolve(recording);
      }
      return finished;
    },
    cancel: () => {
      if (finished) return;
      opts.onLevel?.(0);
      cleanup();
      finished = Promise.resolve({ wav: new Uint8Array(0), durationMs: 0 });
    },
  };
}

interface Delivery {
  wav: Uint8Array;
  durationMs: number;
}

/** wavToBase64 encodes bytes for the Go binding without blowing the stack. */
export function wavToBase64(bytes: Uint8Array): string {
  const block = 0x8000;
  let binary = "";
  for (let i = 0; i < bytes.length; i += block) {
    binary += String.fromCharCode(...bytes.subarray(i, i + block));
  }
  return btoa(binary);
}

function resample(input: Float32Array, fromRate: number, toRate: number): Float32Array {
  if (input.length === 0 || fromRate === toRate) return input;
  const ratio = fromRate / toRate;
  const length = Math.max(1, Math.round(input.length / ratio));
  const out = new Float32Array(length);
  for (let i = 0; i < length; i++) {
    const pos = i * ratio;
    const left = Math.floor(pos);
    const right = Math.min(left + 1, input.length - 1);
    const frac = pos - left;
    out[i] = input[left] * (1 - frac) + input[right] * frac;
  }
  return out;
}

function encodeWav(samples: Float32Array): Uint8Array {
  const dataSize = samples.length * 2;
  const buffer = new ArrayBuffer(44 + dataSize);
  const view = new DataView(buffer);
  const writeText = (offset: number, text: string) => {
    for (let i = 0; i < text.length; i++) view.setUint8(offset + i, text.charCodeAt(i));
  };
  writeText(0, "RIFF");
  view.setUint32(4, 36 + dataSize, true);
  writeText(8, "WAVE");
  writeText(12, "fmt ");
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, TARGET_SAMPLE_RATE, true);
  view.setUint32(28, TARGET_SAMPLE_RATE * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  writeText(36, "data");
  view.setUint32(40, dataSize, true);
  for (let i = 0; i < samples.length; i++) {
    const value = Math.max(-1, Math.min(1, samples[i]));
    view.setInt16(44 + i * 2, value < 0 ? value * 0x8000 : value * 0x7fff, true);
  }
  return new Uint8Array(buffer);
}

function levelOf(samples: Float32Array): number {
  let sum = 0;
  for (let i = 0; i < samples.length; i++) sum += samples[i] * samples[i];
  const rms = Math.sqrt(sum / Math.max(1, samples.length));
  return Math.min(1, rms * 4);
}

function stopTracks(stream: MediaStream) {
  for (const track of stream.getTracks()) track.stop();
}

function microphoneError(err: unknown): Error {
  const name = err instanceof DOMException ? err.name : "";
  switch (name) {
    case "NotAllowedError":
    case "SecurityError":
      return new Error("麦克风权限被拒绝，请在系统设置 → 隐私与安全性 → 麦克风 中允许“哪吒”");
    case "NotFoundError":
      return new Error("未找到可用的麦克风");
    case "NotReadableError":
      return new Error("麦克风被其他程序占用");
    default:
      return new Error(`无法使用麦克风：${errorText(err)}`);
  }
}

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
