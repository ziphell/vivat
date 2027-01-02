#ifndef VIVAT_ORT_SHIM_H
#define VIVAT_ORT_SHIM_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// Element kinds (match ONNXTensorElementDataType): 1 = float32, 7 = int64.
enum {
  VIVAT_ORT_FLOAT32 = 1,
  VIVAT_ORT_INT64 = 7
};

typedef struct {
  const char* name;
  int kind;
  int rank;
  int64_t dims[8];
  const void* data;
  size_t bytes;
} vivat_ort_in;

typedef struct {
  void* data;
  size_t bytes;
  int kind;
  int rank;
  int64_t dims[8];
} vivat_ort_out;

int vivat_ort_init(const char* libpath, char* err, int errlen);
const char* vivat_ort_version(void);
void vivat_ort_shutdown(void);

void* vivat_ort_session_open(const char* model_path, int threads, const char* provider,
                             const char* const* option_keys, const char* const* option_vals, int nopts,
                             char* err, int errlen);
// Register an execution-provider plugin library (ORT 1.22+ plugin EP API, e.g.
// onnxruntime-ep-openvino) under registration_name.
int vivat_ort_register_ep_plugin(const char* registration_name, const char* plugin_path, char* err, int errlen);
// Open a session whose execution provider is a device enumerated by a
// registered plugin EP. device_filter: "AUTO" (OpenVINO AUTO meta device),
// "CPU", "GPU"/"GPU.N", or "" (any OpenVINO device). Options are passed as
// provider options (e.g. load_config).
void* vivat_ort_session_open_plugin(const char* model_path, int threads, const char* device_filter,
                                    const char* const* option_keys, const char* const* option_vals, int nopts,
                                    char* err, int errlen);
void vivat_ort_session_close(void* session);

int vivat_ort_input_count(void* session);
int vivat_ort_output_count(void* session);
int vivat_ort_io_name(void* session, int is_output, int index, char* name, int namelen);

int vivat_ort_run(void* session, const vivat_ort_in* ins, int n_in,
                  const char* const* out_names, int n_out, vivat_ort_out* outs,
                  char* err, int errlen);
void vivat_ort_free(void* p);

#ifdef __cplusplus
}
#endif

#endif
