# Energy pricing

Use the [spatial shifting example](spatial-shifting/README.md) to compare
regional routing policies on the same recorded workload.

- [Grid prices](data/hub_lmps_2026-07-17.csv). Five-minute prices from
  07:00 to 19:55 UTC on July 17, 2026. The four hubs are
  `TH_NP15_GEN-APND` in northern California, `.H.INTERNAL_HUB` in New
  England, `LOUISIANA.HUB` in Louisiana, and `MINN.HUB` in Minnesota. We
  collected these prices with [Grid Status](https://github.com/kmax12/gridstatus).
- [Workload](data/workload.jsonl). Token counts from 7,405
  [HotpotQA](../hotpotqa-distractor/README.md) questions and 22,215 model
  calls. Each policy replays the same calls.

The replay uses a simulated inference backend. The experiment measures
routing and price accounting with a fixed workload.
