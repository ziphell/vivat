//go:build linux && cgo

// Thin C shim over the ONNX Runtime C API. The library is dlopen'ed at
// runtime (so one binary works with the CPU, OpenVINO or CUDA builds placed
// at VIVAT_ORT_LIB) and compiled against the pinned 1.24 headers (ORT API
// version 24; newer runtime libraries answer GetApi(24) with an
// ABI-compatible prefix of the API table).
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "onnxruntime_c_api.h"
#include "shim.h"

static void* g_lib = NULL;
static const OrtApiBase* g_base = NULL;
static const OrtApi* g_api = NULL;
static OrtEnv* g_env = NULL;

static void set_err(char* err, int errlen, const char* msg) {
  if (err && errlen > 0) snprintf(err, (size_t)errlen, "%s", msg ? msg : "");
}

static void set_ort_err(char* err, int errlen, const char* what, OrtStatus* st) {
  if (err && errlen > 0) {
    const char* m = st ? g_api->GetErrorMessage(st) : "unknown error";
    snprintf(err, (size_t)errlen, "%s: %s", what, m);
  }
  if (st) g_api->ReleaseStatus(st);
}

int vivat_ort_init(const char* libpath, char* err, int errlen) {
  if (g_api) return 0;
  if (!libpath || !libpath[0]) {
    set_err(err, errlen, "no libonnxruntime path given");
    return 1;
  }
  g_lib = dlopen(libpath, RTLD_NOW | RTLD_LOCAL);
  if (!g_lib) {
    set_err(err, errlen, dlerror());
    return 1;
  }
  const OrtApiBase* (*get_base)(void) = (const OrtApiBase* (*)(void))dlsym(g_lib, "OrtGetApiBase");
  if (!get_base) {
    set_err(err, errlen, "OrtGetApiBase symbol not found");
    return 2;
  }
  g_base = get_base();
  const OrtApi* api = NULL;
  for (uint32_t v = ORT_API_VERSION; v >= 12 && !api; v--) api = g_base->GetApi(v);
  if (!api) {
    set_err(err, errlen, "no compatible ONNX Runtime C API version (need <= 24)");
    return 3;
  }
  g_api = api;
  OrtLoggingLevel level = ORT_LOGGING_LEVEL_WARNING;
  const char* lvl = getenv("VIVAT_ORT_LOG");
  if (lvl) {
    if (strcmp(lvl, "info") == 0) level = ORT_LOGGING_LEVEL_INFO;
    else if (strcmp(lvl, "verbose") == 0) level = ORT_LOGGING_LEVEL_VERBOSE;
  }
  OrtStatus* st = g_api->CreateEnv(level, "vivat", &g_env);
  if (st) {
    set_ort_err(err, errlen, "CreateEnv", st);
    g_api = NULL;
    return 4;
  }
  return 0;
}

const char* vivat_ort_version(void) {
  if (g_base) return g_base->GetVersionString();
  return "";
}

void vivat_ort_shutdown(void) {
  if (g_api && g_env) {
    g_api->ReleaseEnv(g_env);
    g_env = NULL;
  }
  g_api = NULL;
  g_base = NULL;
  if (g_lib) {
    dlclose(g_lib);
    g_lib = NULL;
  }
}

void* vivat_ort_session_open(const char* model_path, int threads, const char* provider,
                             const char* const* option_keys, const char* const* option_vals, int nopts,
                             char* err, int errlen) {
  if (!g_api) {
    set_err(err, errlen, "onnx runtime not initialized");
    return NULL;
  }
  OrtSessionOptions* so = NULL;
  OrtStatus* st = g_api->CreateSessionOptions(&so);
  if (st) {
    set_ort_err(err, errlen, "CreateSessionOptions", st);
    return NULL;
  }
  g_api->SetIntraOpNumThreads(so, threads > 0 ? threads : 1);
  g_api->SetInterOpNumThreads(so, 1);
  g_api->SetSessionGraphOptimizationLevel(so, ORT_ENABLE_ALL);
  if (provider && provider[0]) {
    if (strcmp(provider, "CUDAExecutionProvider") == 0 || strcmp(provider, "CUDA") == 0) {
      OrtCUDAProviderOptionsV2* copts = NULL;
      st = g_api->CreateCUDAProviderOptions(&copts);
      if (!st) {
        for (int i = 0; i < nopts && !st; i++) {
          st = g_api->UpdateCUDAProviderOptionsWithValue(copts, option_keys[i], (void*)option_vals[i]);
        }
      }
      if (!st) st = g_api->SessionOptionsAppendExecutionProvider_CUDA_V2(so, copts);
      if (copts) g_api->ReleaseCUDAProviderOptions(copts);
      if (st) {
        set_ort_err(err, errlen, "SessionOptionsAppendExecutionProvider_CUDA_V2", st);
        g_api->ReleaseSessionOptions(so);
        return NULL;
      }
    } else if (strcmp(provider, "OpenVINOExecutionProvider") == 0 || strcmp(provider, "OpenVINO") == 0) {
      st = g_api->SessionOptionsAppendExecutionProvider_OpenVINO_V2(so, option_keys, option_vals, (size_t)nopts);
      if (st) {
        set_ort_err(err, errlen, "SessionOptionsAppendExecutionProvider_OpenVINO_V2", st);
        g_api->ReleaseSessionOptions(so);
        return NULL;
      }
    } else {
      st = g_api->SessionOptionsAppendExecutionProvider(so, provider, option_keys, option_vals, (size_t)nopts);
      if (st) {
        set_ort_err(err, errlen, "SessionOptionsAppendExecutionProvider", st);
        g_api->ReleaseSessionOptions(so);
        return NULL;
      }
    }
  }
  OrtSession* sess = NULL;
  st = g_api->CreateSession(g_env, model_path, so, &sess);
  g_api->ReleaseSessionOptions(so);
  if (st) {
    set_ort_err(err, errlen, "CreateSession", st);
    return NULL;
  }
  return (void*)sess;
}

int vivat_ort_register_ep_plugin(const char* registration_name, const char* plugin_path, char* err, int errlen) {
  if (!g_api || !g_env) {
    set_err(err, errlen, "onnx runtime not initialized");
    return 1;
  }
  OrtStatus* st = g_api->RegisterExecutionProviderLibrary(g_env, registration_name, plugin_path);
  if (st) {
    set_ort_err(err, errlen, "RegisterExecutionProviderLibrary", st);
    return 2;
  }
  return 0;
}

// pick_plugin_device finds the OrtEpDevice matching device_filter for the
// OpenVINO plugin EP. The returned device is owned by the ORT environment.
static const OrtEpDevice* pick_plugin_device(const char* device_filter, char* err, int errlen) {
  const OrtEpDevice* const* devices = NULL;
  size_t n = 0;
  OrtStatus* st = g_api->GetEpDevices(g_env, &devices, &n);
  if (st) {
    set_ort_err(err, errlen, "GetEpDevices", st);
    return NULL;
  }
  const char* want = (device_filter && device_filter[0]) ? device_filter : "AUTO";
  char avail[512];
  size_t used = 0;
  avail[0] = 0;
  const OrtEpDevice* fallback = NULL;
  for (size_t i = 0; i < n; i++) {
    const OrtEpDevice* d = devices[i];
    const char* ep = g_api->EpDevice_EpName(d);
    if (!ep || strncmp(ep, "OpenVINOExecutionProvider", 25) != 0) continue;
    const OrtKeyValuePairs* md = g_api->EpDevice_EpMetadata(d);
    const char* ov = md ? g_api->GetKeyValue(md, "ov_device") : NULL;
    if (ov && used + strlen(ov) + 24 < sizeof(avail)) {
      used += (size_t)snprintf(avail + used, sizeof(avail) - used, "%s%s", used ? ", " : "", ov);
    }
    if (strcmp(want, "AUTO") == 0) {
      // The AUTO meta device is its own OrtEpDevice (EP name ...AUTO).
      if (strstr(ep, ".AUTO") != NULL) return d;
      if (!fallback) fallback = d;
      continue;
    }
    if (!ov) continue;
    if (strcmp(want, ov) == 0) return d;
    if (strcmp(want, "GPU") == 0 && strncmp(ov, "GPU.", 4) == 0) return d;
    if (!fallback) fallback = d;
  }
  if (strcmp(want, "AUTO") == 0 && fallback) return fallback;
  if (want[0] == 0 && fallback) return fallback;
  if (err && errlen > 0) {
    snprintf(err, (size_t)errlen, "no OpenVINO plugin device matching %q (available ov_device: %s)", want, avail[0] ? avail : "none");
  }
  return NULL;
}

void* vivat_ort_session_open_plugin(const char* model_path, int threads, const char* device_filter,
                                    const char* const* option_keys, const char* const* option_vals, int nopts,
                                    char* err, int errlen) {
  if (!g_api || !g_env) {
    set_err(err, errlen, "onnx runtime not initialized");
    return NULL;
  }
  const OrtEpDevice* dev = pick_plugin_device(device_filter, err, errlen);
  if (!dev) return NULL;
  OrtSessionOptions* so = NULL;
  OrtStatus* st = g_api->CreateSessionOptions(&so);
  if (st) {
    set_ort_err(err, errlen, "CreateSessionOptions", st);
    return NULL;
  }
  (void)g_api->SetIntraOpNumThreads(so, threads > 0 ? threads : 1);
  (void)g_api->SetInterOpNumThreads(so, 1);
  (void)g_api->SetSessionGraphOptimizationLevel(so, ORT_ENABLE_ALL);
  const OrtEpDevice* selected[1];
  selected[0] = dev;
  st = g_api->SessionOptionsAppendExecutionProvider_V2(so, g_env, selected, 1, option_keys, option_vals, (size_t)nopts);
  if (st) {
    set_ort_err(err, errlen, "SessionOptionsAppendExecutionProvider_V2", st);
    g_api->ReleaseSessionOptions(so);
    return NULL;
  }
  OrtSession* sess = NULL;
  st = g_api->CreateSession(g_env, model_path, so, &sess);
  g_api->ReleaseSessionOptions(so);
  if (st) {
    set_ort_err(err, errlen, "CreateSession", st);
    return NULL;
  }
  return (void*)sess;
}

void vivat_ort_session_close(void* session) {
  if (g_api && session) g_api->ReleaseSession((OrtSession*)session);
}

int vivat_ort_input_count(void* session) {
  size_t n = 0;
  if (g_api && session) g_api->SessionGetInputCount((const OrtSession*)session, &n);
  return (int)n;
}

int vivat_ort_output_count(void* session) {
  size_t n = 0;
  if (g_api && session) g_api->SessionGetOutputCount((const OrtSession*)session, &n);
  return (int)n;
}

int vivat_ort_io_name(void* session, int is_output, int index, char* name, int namelen) {
  if (!g_api || !session || !name || namelen <= 0) return 1;
  OrtAllocator* alloc = NULL;
  if (g_api->GetAllocatorWithDefaultOptions(&alloc) != NULL || !alloc) return 2;
  char* s = NULL;
  OrtStatus* st;
  if (is_output) {
    st = g_api->SessionGetOutputName((const OrtSession*)session, (size_t)index, alloc, &s);
  } else {
    st = g_api->SessionGetInputName((const OrtSession*)session, (size_t)index, alloc, &s);
  }
  if (st) {
    g_api->ReleaseStatus(st);
    return 3;
  }
  snprintf(name, (size_t)namelen, "%s", s ? s : "");
  if (s) g_api->AllocatorFree(alloc, s);
  return 0;
}

int vivat_ort_run(void* session, const vivat_ort_in* ins, int n_in,
                  const char* const* out_names, int n_out, vivat_ort_out* outs,
                  char* err, int errlen) {
  if (!g_api || !session) {
    set_err(err, errlen, "session not open");
    return 1;
  }
  if (n_in > 16 || n_out > 8) {
    set_err(err, errlen, "too many inputs or outputs");
    return 2;
  }
  OrtMemoryInfo* mem = NULL;
  OrtStatus* st = g_api->CreateCpuMemoryInfo(OrtArenaAllocator, OrtMemTypeDefault, &mem);
  if (st) {
    set_ort_err(err, errlen, "CreateCpuMemoryInfo", st);
    return 3;
  }
  OrtValue* values[16];
  OrtValue* results[8];
  const char* in_names[16];
  int rc = 0;
  for (int i = 0; i < 16; i++) values[i] = NULL;
  for (int i = 0; i < 8; i++) results[i] = NULL;
  for (int i = 0; i < n_in; i++) {
    in_names[i] = ins[i].name;
    // Zero-sized tensors (e.g. no images in a text-only run: [0,512]) carry
    // a valid non-null pointer with a zero byte length.
    void* data = (void*)ins[i].data;
    if (!data || ins[i].bytes == 0) {
      static char dummy = 0;
      data = &dummy;
    }
    st = g_api->CreateTensorWithDataAsOrtValue(mem, data, ins[i].bytes, ins[i].dims, (size_t)ins[i].rank,
                                               (ONNXTensorElementDataType)ins[i].kind, &values[i]);
    if (st) {
      set_ort_err(err, errlen, ins[i].name, st);
      rc = 4;
      goto done;
    }
  }
  st = g_api->Run((OrtSession*)session, NULL, in_names, (const OrtValue* const*)values, (size_t)n_in,
                  out_names, (size_t)n_out, results);
  if (st) {
    set_ort_err(err, errlen, "Run", st);
    rc = 5;
    goto done;
  }
  for (int i = 0; i < n_out; i++) {
    int is_tensor = 0;
    if (!results[i]) {
      set_err(err, errlen, "missing output");
      rc = 6;
      goto done;
    }
    st = g_api->IsTensor(results[i], &is_tensor);
    if (st) {
      set_ort_err(err, errlen, "IsTensor", st);
      rc = 6;
      goto done;
    }
    if (!is_tensor) {
      set_err(err, errlen, "output is not a tensor");
      rc = 6;
      goto done;
    }
    OrtTensorTypeAndShapeInfo* info = NULL;
    st = g_api->GetTensorTypeAndShape(results[i], &info);
    if (st) {
      set_ort_err(err, errlen, "GetTensorTypeAndShape", st);
      rc = 7;
      goto done;
    }
    size_t count = 0;
    g_api->GetTensorShapeElementCount(info, &count);
    size_t rank = 0;
    g_api->GetDimensionsCount(info, &rank);
    if (rank > 8) rank = 8;
    int64_t dims[8] = {0};
    if (rank > 0) g_api->GetDimensions(info, dims, rank);
    ONNXTensorElementDataType et = ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT;
    g_api->GetTensorElementType(info, &et);
    size_t elem = 4;
    if (et == ONNX_TENSOR_ELEMENT_DATA_TYPE_INT64) elem = 8;
    else if (et == ONNX_TENSOR_ELEMENT_DATA_TYPE_FLOAT) elem = 4;
    else if (et == ONNX_TENSOR_ELEMENT_DATA_TYPE_INT32) elem = 4;
    void* data = NULL;
    g_api->GetTensorMutableData(results[i], &data);
    size_t bytes = count * elem;
    void* copy = NULL;
    if (bytes > 0) {
      copy = malloc(bytes);
      if (!copy) {
        g_api->ReleaseTensorTypeAndShapeInfo(info);
        set_err(err, errlen, "out of memory copying output");
        rc = 8;
        goto done;
      }
      memcpy(copy, data, bytes);
    }
    outs[i].data = copy;
    outs[i].bytes = bytes;
    outs[i].kind = (int)et;
    outs[i].rank = (int)rank;
    for (int d = 0; d < 8; d++) outs[i].dims[d] = dims[d];
    g_api->ReleaseTensorTypeAndShapeInfo(info);
  }
done:
  for (int i = 0; i < n_in; i++)
    if (values[i]) g_api->ReleaseValue(values[i]);
  for (int i = 0; i < n_out; i++)
    if (results[i]) g_api->ReleaseValue(results[i]);
  g_api->ReleaseMemoryInfo(mem);
  return rc;
}

void vivat_ort_free(void* p) { free(p); }
