# CKKS Benchmark & Accuracy Report

## Environment
- **OS / Arch**: linux / amd64 (8 CPUs)
- **Runtime**: go1.27.4
- **Library**: github.com/tuneinsight/lattigo/v6@v6.2.0
- **Methodology**: 5 warmup runs + 30 measured runs, monotonic clock, nearest-rank P95 (`ceil(0.95*n)`)
- **Timestamp**: 2026-12-09T20:09:36+07:00

## Profile: `profile_a` (N=8192, LogQ=[55 40 40], LogP=[55], Scale=2^40, 128-bit)

### Latency (ms)

| Category | Operation | Median (ms) | P95 (ms) | Min (ms) | Max (ms) |
|---|---|---:|---:|---:|---:|
| keygen | generate_params_sk_pk_rlk | 25.786 | 31.380 | 22.642 | 32.067 |
| client_crypto | encrypt_scalar | 14.407 | 17.429 | 11.869 | 17.759 |
| client_crypto | encrypt_vector_meta3 | 13.915 | 18.039 | 11.908 | 18.554 |
| client_crypto | decrypt_scalar | 6.983 | 8.739 | 5.857 | 8.973 |
| client_crypto | decrypt_vector_meta3 | 16.952 | 20.451 | 14.883 | 22.493 |
| server_eval | eval_topup_pure | 0.136 | 0.222 | 0.102 | 0.370 |
| server_eval | eval_topup_with_codec | 13.030 | 15.177 | 10.637 | 16.552 |
| server_eval | eval_transact_pure | 27.202 | 32.179 | 23.652 | 32.656 |
| server_eval | eval_transact_with_codec | 40.917 | 46.514 | 35.846 | 46.667 |
| e2e_http | topup_e2e | 117.950 | 160.050 | 92.510 | 183.174 |
| e2e_http | transact_e2e | 140.850 | 218.078 | 114.710 | 225.962 |
| e2e_http_simd | batch_quote_2_e2e | 78.824 | 126.891 | 66.854 | 131.992 |
| e2e_http_simd | sequential_2_e2e | 241.945 | 291.481 | 219.595 | 297.545 |
| e2e_http_simd | batch_quote_8_e2e | 78.583 | 90.688 | 69.854 | 133.536 |
| e2e_http_simd | sequential_8_e2e | 1137.063 | 1551.785 | 978.264 | 1596.352 |

### Serialized Artifact Sizes

| Artifact | Binary (bytes) | Binary (KiB) | Base64 (bytes) | Base64 (KiB) |
|---|---:|---:|---:|---:|
| params | 251 | 0.25 | 336 | 0.33 |
| secret_key | 262192 | 256.05 | 349592 | 341.40 |
| public_key | 524392 | 512.10 | 699192 | 682.80 |
| relin_key | 1573216 | 1536.34 | 2097624 | 2048.46 |
| ct_balance_fresh | 393566 | 384.34 | 524756 | 512.46 |
| ct_balance_after_topup | 393566 | 384.34 | 524756 | 512.46 |
| ct_balance_after_transact | 131390 | 128.31 | 175188 | 171.08 |
| ct_quantity | 393566 | 384.34 | 524756 | 512.46 |
| ct_metadata | 393566 | 384.34 | 524756 | 512.46 |
| ct_bill | 131390 | 128.31 | 175188 | 171.08 |
| ct_simd_2_qty | 393566 | 384.34 | 524756 | 512.46 |
| ct_simd_2_bills | 131390 | 128.31 | 175188 | 171.08 |
| ct_simd_8_qty | 393566 | 384.34 | 524756 | 512.46 |
| ct_simd_8_bills | 131390 | 128.31 | 175188 | 171.08 |

### Bonus: SIMD Batching vs Sequential

| Batch | Mode | Enc Med (ms) | Eval Pure Med (ms) | Eval Pure P95 (ms) | Dec Med (ms) | Req CT B64 (B) | Resp CT B64 (B) | Max Abs Err |
|---:|---|---:|---:|---:|---:|---:|---:|---:|
| 2 | simd_batch | 14.822 | 26.436 | 35.307 | 7.428 | 524756 | 175188 | 8.538e-05 |
| 2 | sequential | 30.071 | 53.865 | 61.771 | 14.832 | 1049512 | 350376 | 5.554e-05 |
| 8 | simd_batch | 15.048 | 26.074 | 30.229 | 7.640 | 524756 | 175188 | 1.210e-04 |
| 8 | sequential | 124.182 | 215.050 | 279.589 | 59.935 | 4198048 | 1401504 | 2.360e-04 |

### Accuracy Chains (5 Sequential Chains)

| Chain | Ops | Step | Op | Description | Exact y | Decrypted y_hat | Abs Err | Rel Err |
|---|---:|---:|---|---|---:|---:|---:|---:|
| chain_1_standard | 5 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 1.317e-09 | undefined |
| chain_1_standard | 5 | 1 | topup | topup_100k | 100000.000000 | 100000.00000000 | 2.328e-10 | 2.328306e-15 |
| chain_1_standard | 5 | 2 | transact | PRD-001_COMBO10_q2 | 78000.000000 | 77999.99997858 | 2.142e-05 | 2.746497e-10 |
| chain_1_standard | 5 | 3 | transact | PRD-002_NONE_q1 | 53000.000000 | 52999.99998138 | 1.862e-05 | 3.513401e-10 |
| chain_1_standard | 5 | 4 | topup | topup_50k | 103000.000000 | 102999.99998138 | 1.862e-05 | 1.807712e-10 |
| chain_1_standard | 5 | 5 | transact | PRD-003_DISC10_q3 | 54400.000000 | 54399.99994546 | 5.454e-05 | 1.002503e-09 |
| chain_2_decimals | 6 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 1.564e-09 | undefined |
| chain_2_decimals | 6 | 1 | topup | topup_12345.67 | 12345.670000 | 12345.67000000 | 1.182e-10 | 9.571093e-15 |
| chain_2_decimals | 6 | 2 | topup | topup_7654.33 | 20000.000000 | 20000.00000000 | 2.547e-09 | 1.273293e-13 |
| chain_2_decimals | 6 | 3 | transact | PRD-004_CUT500_q0.5 | -2000.000000 | -1999.99999122 | 8.782e-06 | 4.390988e-09 |
| chain_2_decimals | 6 | 4 | transact | PRD-001_NONE_q1 | -14500.000000 | -14499.99998483 | 1.517e-05 | 1.046485e-09 |
| chain_2_decimals | 6 | 5 | topup | topup_5000.25 | -9499.750000 | -9499.74998483 | 1.517e-05 | 1.597372e-09 |
| chain_2_decimals | 6 | 6 | transact | PRD-003_COMBO10_q2 | -41399.750000 | -41399.74995121 | 4.879e-05 | 1.178467e-09 |
| chain_3_zero_and_negative | 5 | 0 | activate | initial_zero_balance | 0.000000 | -0.00000000 | 5.711e-10 | undefined |
| chain_3_zero_and_negative | 5 | 1 | topup | topup_22k | 22000.000000 | 22000.00000000 | 1.299e-09 | 5.903447e-14 |
| chain_3_zero_and_negative | 5 | 2 | transact | PRD-001_COMBO10_q2_exact_zero | 0.000000 | -0.00000641 | 6.407e-06 | undefined |
| chain_3_zero_and_negative | 5 | 3 | topup | topup_30k | 30000.000000 | 29999.99999359 | 6.407e-06 | 2.135552e-10 |
| chain_3_zero_and_negative | 5 | 4 | transact | PRD-002_CUT500_q1 | 5500.000000 | 5499.99998468 | 1.532e-05 | 2.784901e-09 |
| chain_3_zero_and_negative | 5 | 5 | transact | PRD-003_NONE_q1_negative | -12500.000000 | -12500.00000972 | 9.723e-06 | 7.778055e-10 |
| chain_4_interleaved_7ops | 7 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 9.109e-10 | undefined |
| chain_4_interleaved_7ops | 7 | 1 | topup | topup_250k | 250000.000000 | 250000.00000000 | 1.455e-09 | 5.820766e-15 |
| chain_4_interleaved_7ops | 7 | 2 | transact | PRD-004_NONE_q2 | 160000.000000 | 160000.00003548 | 3.548e-05 | 2.217532e-10 |
| chain_4_interleaved_7ops | 7 | 3 | transact | PRD-002_DISC10_q2 | 115000.000000 | 115000.00018593 | 1.859e-04 | 1.616807e-09 |
| chain_4_interleaved_7ops | 7 | 4 | transact | PRD-003_CUT500_q3 | 61500.000000 | 61500.00008578 | 8.578e-05 | 1.394836e-09 |
| chain_4_interleaved_7ops | 7 | 5 | transact | PRD-001_COMBO10_q4 | 17000.000000 | 17000.00006444 | 6.444e-05 | 3.790823e-09 |
| chain_4_interleaved_7ops | 7 | 6 | topup | topup_100k | 117000.000000 | 117000.00006445 | 6.445e-05 | 5.508290e-10 |
| chain_4_interleaved_7ops | 7 | 7 | transact | PRD-004_COMBO10_q2 | 36500.000000 | 36499.99996025 | 3.975e-05 | 1.088958e-09 |
| chain_5_long_8ops | 8 | 0 | activate | initial_zero_balance | 0.000000 | -0.00000000 | 3.900e-11 | undefined |
| chain_5_long_8ops | 8 | 1 | topup | topup_1M | 1000000.000000 | 1000000.00000000 | 6.985e-10 | 6.984919e-16 |
| chain_5_long_8ops | 8 | 2 | topup | topup_0.50 | 1000000.500000 | 1000000.50000000 | 4.657e-10 | 4.656611e-16 |
| chain_5_long_8ops | 8 | 3 | transact | PRD-004_NONE_q5 | 775000.500000 | 775000.50087661 | 8.766e-04 | 1.131115e-09 |
| chain_5_long_8ops | 8 | 4 | transact | PRD-002_DISC10_q4 | 685000.500000 | 685000.50072700 | 7.270e-04 | 1.061319e-09 |
| chain_5_long_8ops | 8 | 5 | transact | PRD-003_CUT500_q6 | 577500.500000 | 577500.50056267 | 5.627e-04 | 9.743259e-10 |
| chain_5_long_8ops | 8 | 6 | transact | PRD-001_COMBO10_q10 | 465500.500000 | 465500.50078282 | 7.828e-04 | 1.681664e-09 |
| chain_5_long_8ops | 8 | 7 | transact | PRD-002_NONE_q3 | 390500.500000 | 390500.50077574 | 7.757e-04 | 1.986526e-09 |
| chain_5_long_8ops | 8 | 8 | topup | topup_25000.75 | 415501.250000 | 415501.25077574 | 7.757e-04 | 1.866995e-09 |

## Profile: `profile_b` (N=16384, LogQ=[60 45 45 45], LogP=[60], Scale=2^45, 128-bit)

### Latency (ms)

| Category | Operation | Median (ms) | P95 (ms) | Min (ms) | Max (ms) |
|---|---|---:|---:|---:|---:|
| keygen | generate_params_sk_pk_rlk | 81.403 | 102.263 | 62.749 | 105.163 |
| client_crypto | encrypt_scalar | 38.429 | 48.895 | 32.816 | 49.775 |
| client_crypto | encrypt_vector_meta3 | 37.518 | 51.385 | 30.734 | 76.224 |
| client_crypto | decrypt_scalar | 52.679 | 79.164 | 39.786 | 88.066 |
| client_crypto | decrypt_vector_meta3 | 62.476 | 83.528 | 42.611 | 98.792 |
| server_eval | eval_topup_pure | 0.569 | 1.158 | 0.352 | 1.216 |
| server_eval | eval_topup_with_codec | 44.280 | 62.113 | 31.452 | 82.670 |
| server_eval | eval_transact_pure | 130.192 | 169.403 | 93.888 | 183.035 |
| server_eval | eval_transact_with_codec | 175.550 | 244.222 | 127.900 | 254.171 |
| e2e_http | topup_e2e | 185.686 | 226.119 | 158.795 | 242.360 |
| e2e_http | transact_e2e | 328.691 | 394.802 | 305.700 | 518.707 |
| e2e_http_simd | batch_quote_2_e2e | 199.223 | 219.181 | 183.563 | 220.995 |
| e2e_http_simd | sequential_2_e2e | 582.033 | 647.087 | 537.244 | 675.307 |
| e2e_http_simd | batch_quote_8_e2e | 194.253 | 213.573 | 181.499 | 225.804 |
| e2e_http_simd | sequential_8_e2e | 2221.393 | 2322.373 | 2131.064 | 2356.457 |

### Serialized Artifact Sizes

| Artifact | Binary (bytes) | Binary (KiB) | Base64 (bytes) | Base64 (KiB) |
|---|---:|---:|---:|---:|
| params | 272 | 0.27 | 364 | 0.36 |
| secret_key | 655416 | 640.05 | 873888 | 853.41 |
| public_key | 1310840 | 1280.12 | 1747788 | 1706.82 |
| relin_key | 5243408 | 5120.52 | 6991212 | 6827.36 |
| ct_balance_fresh | 1048942 | 1024.36 | 1398592 | 1365.81 |
| ct_balance_after_topup | 1048942 | 1024.36 | 1398592 | 1365.81 |
| ct_balance_after_transact | 524622 | 512.33 | 699496 | 683.10 |
| ct_quantity | 1048942 | 1024.36 | 1398592 | 1365.81 |
| ct_metadata | 1048942 | 1024.36 | 1398592 | 1365.81 |
| ct_bill | 524622 | 512.33 | 699496 | 683.10 |
| ct_simd_2_qty | 1048942 | 1024.36 | 1398592 | 1365.81 |
| ct_simd_2_bills | 524622 | 512.33 | 699496 | 683.10 |
| ct_simd_8_qty | 1048942 | 1024.36 | 1398592 | 1365.81 |
| ct_simd_8_bills | 524622 | 512.33 | 699496 | 683.10 |

### Bonus: SIMD Batching vs Sequential

| Batch | Mode | Enc Med (ms) | Eval Pure Med (ms) | Eval Pure P95 (ms) | Dec Med (ms) | Req CT B64 (B) | Resp CT B64 (B) | Max Abs Err |
|---:|---|---:|---:|---:|---:|---:|---:|---:|
| 2 | simd_batch | 40.101 | 104.319 | 237.792 | 37.391 | 1398592 | 699496 | 1.540e-06 |
| 2 | sequential | 219.352 | 539.197 | 659.009 | 215.127 | 2797184 | 1398992 | 8.013e-07 |
| 8 | simd_batch | 96.130 | 236.250 | 315.786 | 93.891 | 1398592 | 699496 | 9.917e-06 |
| 8 | sequential | 268.490 | 681.596 | 884.138 | 243.293 | 11188736 | 5595968 | 2.064e-06 |

### Accuracy Chains (5 Sequential Chains)

| Chain | Ops | Step | Op | Description | Exact y | Decrypted y_hat | Abs Err | Rel Err |
|---|---:|---:|---|---|---:|---:|---:|---:|
| chain_1_standard | 5 | 0 | activate | initial_zero_balance | 0.000000 | -0.00000000 | 2.747e-11 | undefined |
| chain_1_standard | 5 | 1 | topup | topup_100k | 100000.000000 | 100000.00000000 | 2.910e-11 | 2.910383e-16 |
| chain_1_standard | 5 | 2 | transact | PRD-001_COMBO10_q2 | 78000.000000 | 78000.00000056 | 5.632e-07 | 7.220922e-12 |
| chain_1_standard | 5 | 3 | transact | PRD-002_NONE_q1 | 53000.000000 | 52999.99999851 | 1.489e-06 | 2.809645e-11 |
| chain_1_standard | 5 | 4 | topup | topup_50k | 103000.000000 | 102999.99999851 | 1.489e-06 | 1.445754e-11 |
| chain_1_standard | 5 | 5 | transact | PRD-003_DISC10_q3 | 54400.000000 | 54399.99999601 | 3.993e-06 | 7.339729e-11 |
| chain_2_decimals | 6 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 2.285e-11 | undefined |
| chain_2_decimals | 6 | 1 | topup | topup_12345.67 | 12345.670000 | 12345.67000000 | 5.646e-11 | 4.573379e-15 |
| chain_2_decimals | 6 | 2 | topup | topup_7654.33 | 20000.000000 | 20000.00000000 | 8.731e-11 | 4.365575e-15 |
| chain_2_decimals | 6 | 3 | transact | PRD-004_CUT500_q0.5 | -2000.000000 | -1999.99999859 | 1.413e-06 | 7.064107e-10 |
| chain_2_decimals | 6 | 4 | transact | PRD-001_NONE_q1 | -14500.000000 | -14499.99999923 | 7.743e-07 | 5.340089e-11 |
| chain_2_decimals | 6 | 5 | topup | topup_5000.25 | -9499.750000 | -9499.74999923 | 7.743e-07 | 8.151183e-11 |
| chain_2_decimals | 6 | 6 | transact | PRD-003_COMBO10_q2 | -41399.750000 | -41399.75000032 | 3.170e-07 | 7.656146e-12 |
| chain_3_zero_and_negative | 5 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 3.220e-11 | undefined |
| chain_3_zero_and_negative | 5 | 1 | topup | topup_22k | 22000.000000 | 22000.00000000 | 3.638e-12 | 1.653627e-16 |
| chain_3_zero_and_negative | 5 | 2 | transact | PRD-001_COMBO10_q2_exact_zero | 0.000000 | -0.00000081 | 8.094e-07 | undefined |
| chain_3_zero_and_negative | 5 | 3 | topup | topup_30k | 30000.000000 | 29999.99999919 | 8.094e-07 | 2.697925e-11 |
| chain_3_zero_and_negative | 5 | 4 | transact | PRD-002_CUT500_q1 | 5500.000000 | 5499.99999951 | 4.865e-07 | 8.844886e-11 |
| chain_3_zero_and_negative | 5 | 5 | transact | PRD-003_NONE_q1_negative | -12500.000000 | -12500.00000133 | 1.329e-06 | 1.062886e-10 |
| chain_4_interleaved_7ops | 7 | 0 | activate | initial_zero_balance | 0.000000 | -0.00000000 | 3.874e-11 | undefined |
| chain_4_interleaved_7ops | 7 | 1 | topup | topup_250k | 250000.000000 | 250000.00000000 | 5.821e-11 | 2.328306e-16 |
| chain_4_interleaved_7ops | 7 | 2 | transact | PRD-004_NONE_q2 | 160000.000000 | 159999.99999666 | 3.337e-06 | 2.085326e-11 |
| chain_4_interleaved_7ops | 7 | 3 | transact | PRD-002_DISC10_q2 | 115000.000000 | 114999.99999619 | 3.812e-06 | 3.314977e-11 |
| chain_4_interleaved_7ops | 7 | 4 | transact | PRD-003_CUT500_q3 | 61500.000000 | 61499.99999223 | 7.767e-06 | 1.262863e-10 |
| chain_4_interleaved_7ops | 7 | 5 | transact | PRD-001_COMBO10_q4 | 17000.000000 | 16999.99999295 | 7.051e-06 | 4.147493e-10 |
| chain_4_interleaved_7ops | 7 | 6 | topup | topup_100k | 117000.000000 | 116999.99999295 | 7.051e-06 | 6.026259e-11 |
| chain_4_interleaved_7ops | 7 | 7 | transact | PRD-004_COMBO10_q2 | 36500.000000 | 36499.99999729 | 2.711e-06 | 7.428533e-11 |
| chain_5_long_8ops | 8 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 1.364e-11 | undefined |
| chain_5_long_8ops | 8 | 1 | topup | topup_1M | 1000000.000000 | 1000000.00000000 | 1.164e-10 | 1.164153e-16 |
| chain_5_long_8ops | 8 | 2 | topup | topup_0.50 | 1000000.500000 | 1000000.50000000 | 2.328e-10 | 2.328305e-16 |
| chain_5_long_8ops | 8 | 3 | transact | PRD-004_NONE_q5 | 775000.500000 | 775000.49999496 | 5.042e-06 | 6.506185e-12 |
| chain_5_long_8ops | 8 | 4 | transact | PRD-002_DISC10_q4 | 685000.500000 | 685000.49999888 | 1.118e-06 | 1.631513e-12 |
| chain_5_long_8ops | 8 | 5 | transact | PRD-003_CUT500_q6 | 577500.500000 | 577500.49998947 | 1.053e-05 | 1.822770e-11 |
| chain_5_long_8ops | 8 | 6 | transact | PRD-001_COMBO10_q10 | 465500.500000 | 465500.49998480 | 1.520e-05 | 3.265628e-11 |
| chain_5_long_8ops | 8 | 7 | transact | PRD-002_NONE_q3 | 390500.500000 | 390500.49998776 | 1.224e-05 | 3.133342e-11 |
| chain_5_long_8ops | 8 | 8 | topup | topup_25000.75 | 415501.250000 | 415501.24998776 | 1.224e-05 | 2.944808e-11 |

