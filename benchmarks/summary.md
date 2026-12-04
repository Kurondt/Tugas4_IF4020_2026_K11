# CKKS Benchmark & Accuracy Report

## Environment
- **OS / Arch**: windows / amd64 (14 CPUs)
- **Runtime**: go1.27.3
- **Library**: github.com/tuneinsight/lattigo/v6@v6.2.0
- **Methodology**: 5 warmup runs + 30 measured runs, monotonic clock, nearest-rank P95 (`ceil(0.95*n)`)
- **Timestamp**: 2026-12-04T20:37:29+07:00

## Profile: `profile_a` (N=8192, LogQ=[55 40 40], LogP=[55], Scale=2^40, 128-bit)

### Latency (ms)

| Category | Operation | Median (ms) | P95 (ms) | Min (ms) | Max (ms) |
|---|---|---:|---:|---:|---:|
| keygen | generate_params_sk_pk_rlk | 16.112 | 20.556 | 12.158 | 21.204 |
| client_crypto | encrypt_scalar | 9.971 | 13.166 | 2.444 | 13.717 |
| client_crypto | encrypt_vector_meta3 | 9.252 | 16.559 | 4.104 | 16.818 |
| client_crypto | decrypt_scalar | 5.091 | 13.667 | 0.000 | 13.914 |
| client_crypto | decrypt_vector_meta3 | 16.065 | 24.442 | 6.309 | 26.090 |
| server_eval | eval_topup_pure | 0.000 | 1.052 | 0.000 | 2.025 |
| server_eval | eval_topup_with_codec | 8.132 | 10.808 | 1.536 | 13.274 |
| server_eval | eval_transact_pure | 19.029 | 24.682 | 14.464 | 25.581 |
| server_eval | eval_transact_with_codec | 28.813 | 37.061 | 22.585 | 37.528 |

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
| 2 | simd_batch | 9.963 | 20.573 | 28.291 | 5.549 | 524756 | 175188 | 2.479e-05 |
| 2 | sequential | 19.486 | 39.841 | 49.001 | 8.889 | 1049512 | 350376 | 1.481e-05 |
| 8 | simd_batch | 10.078 | 20.836 | 26.854 | 4.204 | 524756 | 175188 | 4.865e-04 |
| 8 | sequential | 80.497 | 158.852 | 178.254 | 36.061 | 4198048 | 1401504 | 6.440e-05 |

### Accuracy Chains (5 Sequential Chains)

| Chain | Ops | Step | Op | Description | Exact y | Decrypted y_hat | Abs Err | Rel Err |
|---|---:|---:|---|---|---:|---:|---:|---:|
| chain_1_standard | 5 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 8.773e-11 | undefined |
| chain_1_standard | 5 | 1 | topup | topup_100k | 100000.000000 | 100000.00000000 | 1.048e-09 | 1.047738e-14 |
| chain_1_standard | 5 | 2 | transact | PRD-001_COMBO10_q2 | 78000.000000 | 77999.99999083 | 9.170e-06 | 1.175679e-10 |
| chain_1_standard | 5 | 3 | transact | PRD-002_NONE_q1 | 53000.000000 | 52999.99998124 | 1.876e-05 | 3.540027e-10 |
| chain_1_standard | 5 | 4 | topup | topup_50k | 103000.000000 | 102999.99998124 | 1.876e-05 | 1.821482e-10 |
| chain_1_standard | 5 | 5 | transact | PRD-003_DISC10_q3 | 54400.000000 | 54399.99993090 | 6.910e-05 | 1.270244e-09 |
| chain_2_decimals | 6 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 1.191e-10 | undefined |
| chain_2_decimals | 6 | 1 | topup | topup_12345.67 | 12345.670000 | 12345.67000000 | 4.603e-10 | 3.728247e-14 |
| chain_2_decimals | 6 | 2 | topup | topup_7654.33 | 20000.000000 | 20000.00000000 | 2.910e-11 | 1.455192e-15 |
| chain_2_decimals | 6 | 3 | transact | PRD-004_CUT500_q0.5 | -2000.000000 | -2000.00000054 | 5.371e-07 | 2.685282e-10 |
| chain_2_decimals | 6 | 4 | transact | PRD-001_NONE_q1 | -14500.000000 | -14499.99998294 | 1.706e-05 | 1.176324e-09 |
| chain_2_decimals | 6 | 5 | topup | topup_5000.25 | -9499.750000 | -9499.74998294 | 1.706e-05 | 1.795386e-09 |
| chain_2_decimals | 6 | 6 | transact | PRD-003_COMBO10_q2 | -41399.750000 | -41399.75000003 | 2.962e-08 | 7.154735e-13 |
| chain_3_zero_and_negative | 5 | 0 | activate | initial_zero_balance | 0.000000 | -0.00000000 | 2.577e-10 | undefined |
| chain_3_zero_and_negative | 5 | 1 | topup | topup_22k | 22000.000000 | 22000.00000000 | 4.802e-10 | 2.182787e-14 |
| chain_3_zero_and_negative | 5 | 2 | transact | PRD-001_COMBO10_q2_exact_zero | 0.000000 | 0.00001552 | 1.552e-05 | undefined |
| chain_3_zero_and_negative | 5 | 3 | topup | topup_30k | 30000.000000 | 30000.00001552 | 1.552e-05 | 5.173400e-10 |
| chain_3_zero_and_negative | 5 | 4 | transact | PRD-002_CUT500_q1 | 5500.000000 | 5499.99999062 | 9.383e-06 | 1.706073e-09 |
| chain_3_zero_and_negative | 5 | 5 | transact | PRD-003_NONE_q1_negative | -12500.000000 | -12500.00001412 | 1.412e-05 | 1.129744e-09 |
| chain_4_interleaved_7ops | 7 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 1.128e-09 | undefined |
| chain_4_interleaved_7ops | 7 | 1 | topup | topup_250k | 250000.000000 | 250000.00000000 | 3.783e-10 | 1.513399e-15 |
| chain_4_interleaved_7ops | 7 | 2 | transact | PRD-004_NONE_q2 | 160000.000000 | 159999.99999162 | 8.384e-06 | 5.240254e-11 |
| chain_4_interleaved_7ops | 7 | 3 | transact | PRD-002_DISC10_q2 | 115000.000000 | 114999.99993786 | 6.214e-05 | 5.403678e-10 |
| chain_4_interleaved_7ops | 7 | 4 | transact | PRD-003_CUT500_q3 | 61500.000000 | 61499.99998551 | 1.449e-05 | 2.356678e-10 |
| chain_4_interleaved_7ops | 7 | 5 | transact | PRD-001_COMBO10_q4 | 17000.000000 | 17000.00001280 | 1.280e-05 | 7.531108e-10 |
| chain_4_interleaved_7ops | 7 | 6 | topup | topup_100k | 117000.000000 | 117000.00001280 | 1.280e-05 | 1.094254e-10 |
| chain_4_interleaved_7ops | 7 | 7 | transact | PRD-004_COMBO10_q2 | 36500.000000 | 36499.99988870 | 1.113e-04 | 3.049337e-09 |
| chain_5_long_8ops | 8 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 1.744e-10 | undefined |
| chain_5_long_8ops | 8 | 1 | topup | topup_1M | 1000000.000000 | 1000000.00000000 | 8.149e-10 | 8.149073e-16 |
| chain_5_long_8ops | 8 | 2 | topup | topup_0.50 | 1000000.500000 | 1000000.50000000 | 1.281e-09 | 1.280568e-15 |
| chain_5_long_8ops | 8 | 3 | transact | PRD-004_NONE_q5 | 775000.500000 | 775000.50025301 | 2.530e-04 | 3.264623e-10 |
| chain_5_long_8ops | 8 | 4 | transact | PRD-002_DISC10_q4 | 685000.500000 | 685000.50031065 | 3.107e-04 | 4.535079e-10 |
| chain_5_long_8ops | 8 | 5 | transact | PRD-003_CUT500_q6 | 577500.500000 | 577500.50032778 | 3.278e-04 | 5.675793e-10 |
| chain_5_long_8ops | 8 | 6 | transact | PRD-001_COMBO10_q10 | 465500.500000 | 465500.50036498 | 3.650e-04 | 7.840547e-10 |
| chain_5_long_8ops | 8 | 7 | transact | PRD-002_NONE_q3 | 390500.500000 | 390500.50031379 | 3.138e-04 | 8.035679e-10 |
| chain_5_long_8ops | 8 | 8 | topup | topup_25000.75 | 415501.250000 | 415501.25031379 | 3.138e-04 | 7.552149e-10 |

## Profile: `profile_b` (N=16384, LogQ=[60 45 45 45], LogP=[60], Scale=2^45, 128-bit)

### Latency (ms)

| Category | Operation | Median (ms) | P95 (ms) | Min (ms) | Max (ms) |
|---|---|---:|---:|---:|---:|
| keygen | generate_params_sk_pk_rlk | 45.537 | 54.224 | 37.739 | 56.138 |
| client_crypto | encrypt_scalar | 21.746 | 28.440 | 15.563 | 30.614 |
| client_crypto | encrypt_vector_meta3 | 21.484 | 27.625 | 15.621 | 28.424 |
| client_crypto | decrypt_scalar | 17.309 | 21.191 | 10.568 | 22.395 |
| client_crypto | decrypt_vector_meta3 | 21.119 | 26.407 | 15.933 | 27.971 |
| server_eval | eval_topup_pure | 0.000 | 3.678 | 0.000 | 4.852 |
| server_eval | eval_topup_with_codec | 19.725 | 24.390 | 14.507 | 30.562 |
| server_eval | eval_transact_pure | 57.369 | 66.464 | 46.854 | 69.222 |
| server_eval | eval_transact_with_codec | 79.749 | 94.445 | 67.013 | 94.976 |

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
| 2 | simd_batch | 21.381 | 58.837 | 69.438 | 18.416 | 1398592 | 699496 | 8.985e-07 |
| 2 | sequential | 46.779 | 113.074 | 127.090 | 33.383 | 2797184 | 1398992 | 5.670e-06 |
| 8 | simd_batch | 22.963 | 58.344 | 66.598 | 16.745 | 1398592 | 699496 | 1.744e-05 |
| 8 | sequential | 185.063 | 454.621 | 471.262 | 133.759 | 11188736 | 5595968 | 6.854e-06 |

### Accuracy Chains (5 Sequential Chains)

| Chain | Ops | Step | Op | Description | Exact y | Decrypted y_hat | Abs Err | Rel Err |
|---|---:|---:|---|---|---:|---:|---:|---:|
| chain_1_standard | 5 | 0 | activate | initial_zero_balance | 0.000000 | -0.00000000 | 1.576e-10 | undefined |
| chain_1_standard | 5 | 1 | topup | topup_100k | 100000.000000 | 100000.00000000 | 1.892e-10 | 1.891749e-15 |
| chain_1_standard | 5 | 2 | transact | PRD-001_COMBO10_q2 | 78000.000000 | 77999.99999697 | 3.032e-06 | 3.887451e-11 |
| chain_1_standard | 5 | 3 | transact | PRD-002_NONE_q1 | 53000.000000 | 52999.99999675 | 3.247e-06 | 6.126219e-11 |
| chain_1_standard | 5 | 4 | topup | topup_50k | 103000.000000 | 102999.99999675 | 3.247e-06 | 3.152312e-11 |
| chain_1_standard | 5 | 5 | transact | PRD-003_DISC10_q3 | 54400.000000 | 54400.00000571 | 5.707e-06 | 1.049145e-10 |
| chain_2_decimals | 6 | 0 | activate | initial_zero_balance | 0.000000 | -0.00000000 | 1.498e-11 | undefined |
| chain_2_decimals | 6 | 1 | topup | topup_12345.67 | 12345.670000 | 12345.67000000 | 9.451e-11 | 7.655695e-15 |
| chain_2_decimals | 6 | 2 | topup | topup_7654.33 | 20000.000000 | 20000.00000000 | 3.638e-11 | 1.818989e-15 |
| chain_2_decimals | 6 | 3 | transact | PRD-004_CUT500_q0.5 | -2000.000000 | -1999.99999689 | 3.110e-06 | 1.554950e-09 |
| chain_2_decimals | 6 | 4 | transact | PRD-001_NONE_q1 | -14500.000000 | -14499.99999609 | 3.908e-06 | 2.695135e-10 |
| chain_2_decimals | 6 | 5 | topup | topup_5000.25 | -9499.750000 | -9499.74999609 | 3.908e-06 | 4.113586e-10 |
| chain_2_decimals | 6 | 6 | transact | PRD-003_COMBO10_q2 | -41399.750000 | -41399.75000113 | 1.133e-06 | 2.737763e-11 |
| chain_3_zero_and_negative | 5 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 3.234e-11 | undefined |
| chain_3_zero_and_negative | 5 | 1 | topup | topup_22k | 22000.000000 | 22000.00000000 | 2.037e-10 | 9.260310e-15 |
| chain_3_zero_and_negative | 5 | 2 | transact | PRD-001_COMBO10_q2_exact_zero | 0.000000 | 0.00000144 | 1.441e-06 | undefined |
| chain_3_zero_and_negative | 5 | 3 | topup | topup_30k | 30000.000000 | 30000.00000144 | 1.441e-06 | 4.801841e-11 |
| chain_3_zero_and_negative | 5 | 4 | transact | PRD-002_CUT500_q1 | 5500.000000 | 5499.99999907 | 9.312e-07 | 1.693168e-10 |
| chain_3_zero_and_negative | 5 | 5 | transact | PRD-003_NONE_q1_negative | -12500.000000 | -12500.00000043 | 4.314e-07 | 3.451350e-11 |
| chain_4_interleaved_7ops | 7 | 0 | activate | initial_zero_balance | 0.000000 | -0.00000000 | 4.848e-11 | undefined |
| chain_4_interleaved_7ops | 7 | 1 | topup | topup_250k | 250000.000000 | 250000.00000000 | 2.910e-11 | 1.164153e-16 |
| chain_4_interleaved_7ops | 7 | 2 | transact | PRD-004_NONE_q2 | 160000.000000 | 160000.00000803 | 8.030e-06 | 5.018592e-11 |
| chain_4_interleaved_7ops | 7 | 3 | transact | PRD-002_DISC10_q2 | 115000.000000 | 115000.00001454 | 1.454e-05 | 1.263959e-10 |
| chain_4_interleaved_7ops | 7 | 4 | transact | PRD-003_CUT500_q3 | 61500.000000 | 61500.00001372 | 1.372e-05 | 2.230977e-10 |
| chain_4_interleaved_7ops | 7 | 5 | transact | PRD-001_COMBO10_q4 | 17000.000000 | 17000.00001234 | 1.234e-05 | 7.256043e-10 |
| chain_4_interleaved_7ops | 7 | 6 | topup | topup_100k | 117000.000000 | 117000.00001234 | 1.234e-05 | 1.054296e-10 |
| chain_4_interleaved_7ops | 7 | 7 | transact | PRD-004_COMBO10_q2 | 36500.000000 | 36500.00001003 | 1.003e-05 | 2.748002e-10 |
| chain_5_long_8ops | 8 | 0 | activate | initial_zero_balance | 0.000000 | 0.00000000 | 5.655e-11 | undefined |
| chain_5_long_8ops | 8 | 1 | topup | topup_1M | 1000000.000000 | 1000000.00000000 | 2.328e-10 | 2.328306e-16 |
| chain_5_long_8ops | 8 | 2 | topup | topup_0.50 | 1000000.500000 | 1000000.50000000 | 4.657e-10 | 4.656611e-16 |
| chain_5_long_8ops | 8 | 3 | transact | PRD-004_NONE_q5 | 775000.500000 | 775000.49999130 | 8.696e-06 | 1.122033e-11 |
| chain_5_long_8ops | 8 | 4 | transact | PRD-002_DISC10_q4 | 685000.500000 | 685000.49999665 | 3.354e-06 | 4.896578e-12 |
| chain_5_long_8ops | 8 | 5 | transact | PRD-003_CUT500_q6 | 577500.500000 | 577500.49999747 | 2.531e-06 | 4.382655e-12 |
| chain_5_long_8ops | 8 | 6 | transact | PRD-001_COMBO10_q10 | 465500.500000 | 465500.50000923 | 9.227e-06 | 1.982134e-11 |
| chain_5_long_8ops | 8 | 7 | transact | PRD-002_NONE_q3 | 390500.500000 | 390500.50001536 | 1.536e-05 | 3.932567e-11 |
| chain_5_long_8ops | 8 | 8 | topup | topup_25000.75 | 415501.250000 | 415501.25001536 | 1.536e-05 | 3.695944e-11 |

