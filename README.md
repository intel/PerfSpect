# Intel&reg; PerfSpect

[![Build](https://github.com/intel/PerfSpect/actions/workflows/build-test.yml/badge.svg)](https://github.com/intel/PerfSpect/actions/workflows/build-test.yml)[![CodeQL](https://github.com/intel/PerfSpect/actions/workflows/codeql.yml/badge.svg)](https://github.com/intel/PerfSpect/actions/workflows/codeql.yml)[![License](https://img.shields.io/badge/License-BSD--3-blue)](https://github.com/intel/PerfSpect/blob/master/LICENSE)

[Getting PerfSpect](#getting-perfspect) | [Running PerfSpect](#running-perfspect) | [Building PerfSpect](#building-perfspect-from-source)

Intel&reg; PerfSpect is a command-line tool designed to help you analyze and optimize Linux servers and the software running on them. Whether you’re a system administrator, a developer, or a performance engineer, PerfSpect provides comprehensive insights and actionable recommendations to enhance performance and efficiency.

We welcome bug reports and enhancement requests, which can be submitted via the [Issues](https://github.com/intel/PerfSpect/issues) section on GitHub. For those interested in contributing to the code, please refer to the guidelines outlined in the [CONTRIBUTING.md](CONTRIBUTING.md) file.

## Getting PerfSpect

Pre-built PerfSpect releases are available in the repository's [Releases](https://github.com/intel/PerfSpect/releases). Download and extract perfspect.tgz.

```text
wget -qO- https://github.com/intel/PerfSpect/releases/latest/download/perfspect.tgz | tar -xvz
cd perfspect
```

## Running PerfSpect

PerfSpect includes a suite of commands designed to analyze and optimize both system and software performance.

```text
Usage:
  perfspect [command] [flags]
```

### Commands

| Command | Description | Reference |
| ------- | ----------- | --------- |
| [`metrics`](#metrics-command) | CPU core and uncore metrics | [options](docs/perfspect_metrics.md) |
| [`report`](#report-command) | System configuration and health | [options](docs/perfspect_report.md) |
| [`benchmark`](#benchmark-command) | Performance benchmarks | [options](docs/perfspect_benchmark.md) |
| [`telemetry`](#telemetry-command) | System telemetry | [options](docs/perfspect_telemetry.md) |
| [`flamegraph`](#flamegraph-command) | Software call-stacks as flamegraphs | [options](docs/perfspect_flamegraph.md) |
| [`lock`](#lock-command) | Software hot spot, cache-to-cache and lock contention | [options](docs/perfspect_lock.md) |
| [`instructions`](#instructions-command) | Register pressure and instruction mix in hot code | [options](docs/perfspect_instructions.md) |
| [`config`](#config-command) | Modify system configuration | [options](docs/perfspect_config.md) |

> [!TIP]
> Run `perfspect [command] -h` to view command-specific help text. See [`perfspect -h`](docs/perfspect.md) for global options.

Additional commands: [`update`](docs/perfspect_update.md) checks for and applies application updates (Intel network only), and [`extract`](docs/perfspect_extract.md) extracts embedded resources (for developers).

#### Metrics Command

The `metrics` command generates reports containing CPU architectural performance characterization metrics in HTML and CSV formats. Run `perfspect metrics`.

![screenshot of the TMAM page from the metrics command HTML report, provides a description of TMAM on the left and a pie chart showing the 1st and 2nd level TMAM metrics on the right](docs/images/metrics_html_tma.png)

##### Live Metrics

The `metrics` command supports two modes -- default and "live". Default mode behaves as above -- metrics are collected and saved into report files for review.  The "live" mode prints the metrics to stdout where they can be viewed in the console and/or redirected into a file or observability pipeline. Run `perfspect metrics --live`.

![screenshot of live CSV metrics in a text terminal](docs/images/metrics_live.png)

##### Metrics Without Root Permissions

If neither sudo nor root access is available, an administrator must apply the following configuration to the target system(s):

- sysctl -w kernel.perf_event_paranoid=0
- sysctl -w kernel.nmi_watchdog=0
- write '125' to all perf_event_mux_interval_ms files found under /sys/devices/*, for example, `for i in $(find /sys/devices -name perf_event_mux_interval_ms); do echo 125 > $i; done`

Once the configuration changes are applied, use the `--noroot` flag on the command line, for example, `perfspect metrics --noroot`.

##### Refining Metrics to a Specific Time Range

After collecting metrics, you can generate new summary reports for a specific time interval using the [`metrics trim`](docs/perfspect_metrics_trim.md) subcommand. This is useful when you've collected metrics for an entire workload but want to analyze only a specific portion, excluding setup, teardown, or other unwanted phases.

The time range can be specified using either absolute timestamps (seconds since epoch) or relative offsets from the beginning/end of the data. At least one time parameter must be specified.

The trimmed CSV and HTML summary files will be placed in a new output directory. The output directory can be specified using the `--output` flag.

**Examples:**

```text
# Skip the first 10 seconds and last 5 seconds
$ ./perfspect metrics trim --input perfspect_2025-11-28_09-21-56 --start-offset 10 --end-offset 5

# Use absolute timestamps (seconds since epoch)
$ ./perfspect metrics trim --input perfspect_2025-11-28_09-21-56 --start-time 1764174327 --end-time 1764174351
```

##### Prometheus Endpoint

The `metrics` command can expose metrics via a Prometheus compatible `metrics` endpoint. This allows integration with Prometheus monitoring systems. To enable the Prometheus endpoint, use the `--prometheus-server` flag. By default, the endpoint listens on port 9090. The port can be changed using the `--prometheus-server-addr` flag. Run `perfspect metrics --prometheus-server`. See the [example daemonset](docs/perfspect-daemonset.md) for deploying in Kubernetes.

See [`perfspect metrics -h`](docs/perfspect_metrics.md) for the extensive set of options and examples.

#### Report Command

The `report` command generates system configuration reports in a variety of formats. All categories of information are collected by default. See [`perfspect report -h`](docs/perfspect_report.md) for all options.

![screenshot of a small section of the HTML report from the report command](docs/images/report_html.png)

It's possible to report a subset of information by providing command line options. Note that by specifying only the `txt` format, it is printed to stdout, as well as written to a report file.

```text
$ ./perfspect report --bios --format txt
BIOS
====
Vendor:       Intel Corporation
Version:      EGSDCRB1.SYS.1752.P05.2401050248
Release Date: 01/05/2024
```

#### Benchmark Command

The `benchmark` command runs performance micro-benchmarks to evaluate system health and performance characteristics. All benchmarks are run by default unless specific benchmarks are selected. A brief system summary is included in the output by default.

> [!IMPORTANT]
> Benchmarks should be run on idle systems to ensure accurate measurements and to avoid interfering with active workloads.

**Examples:**

```text
./perfspect benchmark                  # Run all benchmarks with system summary
./perfspect benchmark --speed --power  # Run specific benchmarks
./perfspect benchmark --no-summary     # Exclude system summary from output
```

See [`perfspect benchmark -h`](docs/perfspect_benchmark.md) for all options.

| Benchmark | Description |
| --------- | ----------- |
| speed | runs each [stress-ng](https://github.com/ColinIanKing/stress-ng) cpu-method for 1s each, reports the geo-metric mean of all results. |
| power | runs stress-ng to load all cpus to 100% for 60s. Uses [turbostat](https://github.com/torvalds/linux/tree/master/tools/power/x86/turbostat) to measure power. |
| temperature | runs the same micro benchmark as 'power', but extracts maximum temperature from turbostat output. |
| frequency | runs [avx-turbo](https://github.com/travisdowns/avx-turbo) to measure scalar and AVX frequencies across processor's cores. **Note:** Runtime increases with core count. |
| memory | runs [Intel(r) Memory Latency Checker](https://www.intel.com/content/www/us/en/download/736633/intel-memory-latency-checker-intel-mlc.html) (MLC) to measure memory bandwidth and latency. **Note: MLC is not included with PerfSpect.** It can be downloaded from [Intel Memory Latency Checker](https://www.intel.com/content/www/us/en/download/736633/intel-memory-latency-checker-intel-mlc.html). Once downloaded, extract the Linux executable and place it in the perfspect/tools/x86_64 directory. |
| cache | runs MLC to measure L1, L2, and L3 cache idle latency (ns) and maximum bandwidth (GB/s). See Note above about downloading MLC. |
| storage | runs [fio](https://github.com/axboe/fio) for 2 minutes across multiple I/O patterns to measure storage latency, IOPs, and bandwidth. Use --storage-dir to override the default location (/tmp). Minimum 32GB disk space required. |

#### Telemetry Command

The `telemetry` command reports CPU utilization, instruction mix, disk stats, network stats, and more on the specified target(s). All telemetry types are collected by default. To choose telemetry types, see the additional command line options ([`perfspect telemetry -h`](docs/perfspect_telemetry.md)).

![screenshot of the CPU utilization chart from the HTML output of the telemetry command](docs/images/telemetry_html.png)

##### Additional Telemetry via Environment Variables

The following optional telemetry sources can be enabled via environment variables:

| Environment Variable | Description |
| -------------------- | ----------- |
| `PERFSPECT_GAUDI_HLSMI_PATH` | Full path to the Gaudi `hl-smi` binary. When set, enables collection of Intel Gaudi accelerator telemetry (temperature, utilization, memory, power). |
| `PERFSPECT_PDU_HOST` | Raritan PDU hostname or IP address for power telemetry. Requires `PERFSPECT_PDU_USER`, `PERFSPECT_PDU_PASSWORD`, and either `PERFSPECT_PDU_OUTLET` or `PERFSPECT_PDU_OUTLET_LIST` to be set. |
| `PERFSPECT_PDU_USER` | Username for PDU authentication. |
| `PERFSPECT_PDU_PASSWORD` | Password for PDU authentication. |
| `PERFSPECT_PDU_OUTLET` | PDU outlet group identifier to monitor. |
| `PERFSPECT_PDU_OUTLET_LIST` | Comma-separated list of PDU outlet numbers and ranges to monitor (e.g. `19,20` or `1-3,19`). Readings from the listed outlets are summed. Takes precedence over `PERFSPECT_PDU_OUTLET` if both are set. |

#### Flamegraph Command

Software flamegraphs are useful in diagnosing software performance bottlenecks. Run `perfspect flamegraph` to capture a system-wide software flamegraph. Native stacks use frame-pointer `perf` by default; `--dual-native-stacks` adds DWARF recording and merges those stacks with the frame-pointer profile. See [`perfspect flamegraph -h`](docs/perfspect_flamegraph.md) for all options.

> [!TIP]
> By default, flamegraphs are collected using the `cycles:P` event. To analyze different performance aspects, use the `--perf-event` flag to specify an alternative perf event (e.g., `cache-misses`, `instructions`, `branches`, `context-switches`, `mem-loads`, `mem-stores`, etc.).

> [!TIP]
> It's possible to use PerfSpect to extract a flamegraph of a Java workload within a Docker container, but it's first necessary to copy the async profiler library into each container where Java profiling is to happen. To do this:
> 1. Extract PerfSpect's embedded resources with `./perfspect extract --output resources`
> 2. For each container you would like to profile Java code: `docker cp resources/${ARCH}/async-profiler/lib/libasyncProfiler.so ${CONT_NAME}:/dest/path/`
> 3. When running PerfSpect flamegraph, add this flag: `--asprof-args "--libpath /dest/path/libasyncProfiler.so"`
>
> e.g. `./perfspect extract --output resources && docker cp resources/x86_64/async-profiler/lib/libasyncProfiler.so ${CONT_NAME}:/tmp/ && ./perfspect flamegraph --asprof-args "--libpath /tmp/libasyncProfiler.so"`
>
> Note that if PerfSpect is being run remotely, then the async profiler library will need to be copied to the test system and then into the test system's containers.
>
> This applies to `flamegraph` only. [Instruction analysis of containerized Java](#containerized-java-spark-flink-kafka-any-jvm-in-docker) needs a different agent, because async-profiler reports call stacks but does not make the JIT-compiled machine code available to disassemble.

![screenshot of a flamegraph from the HTML output of the flamegraph command](docs/images/flamegraph.png)

#### Lock Command

As systems contain more and more cores, it can be useful to analyze the Linux kernel lock overhead and potential false-sharing that impacts system scalability. Run `perfspect lock` to collect system-wide hot spot, cache-to-cache and lock contention information. Experienced performance engineers can analyze the collected information to identify bottlenecks. See [`perfspect lock -h`](docs/perfspect_lock.md) for all options.

#### Instructions Command

Where `flamegraph` answers "which code is hot", the `instructions` command answers "what is that code
actually doing". It samples the target, disassembles the hottest symbols, and classifies every
instruction to report how much of the hot code is register spill and reload traffic, split by
general-purpose versus vector registers. Run `perfspect instructions` (or `perfspect insn`). See
[`perfspect instructions -h`](docs/perfspect_instructions.md) for all options.

Results are ranked by `GSTK%`, the share of total profile time a symbol spends on stack-memory
instructions. That is deliberately not the same ordering as `HOT%`: a symbol can be very hot while
spilling almost nothing, or carry dense spill code while being too cold to matter.

> [!NOTE]
> Two caveats worth understanding before acting on the output. First, `STACK%` is weighted by samples
> rather than by instruction count, so a symbol can contain a lot of spill code and still report a
> low `STACK%` when something else in it is the real bottleneck. Second, per-symbol analysis needs
> symbols. Stripped binaries are disassembled with `objdump` instead and reported per process and
> binary in their own table, pooling every sampled instruction, so they say which process spills
> but not which function. Anything that still cannot be analyzed is reported as lost coverage. Third,
> `SPILL%` depends on precise sampling (PEBS). On hosts without it, such as many VMs, samples land on
> the wrong instruction; the report and console warn when that happens, and with no precise
> sampling at all the APX estimate is withheld.

For JIT runtimes, pass `--jit`. PerfSpect then records with the monotonic clock and folds
the runtime's jitdump into the recording, so each JIT-compiled method becomes an ordinary
annotatable binary and appears in the table under its real name:

```text
GSTK%  HOT%   STACK%  SPILL%  RELD%  GP%    PRES  Symbol
9.44   43.72  21.59   10.55   11.05  21.59  HIGH  CryptoBench.crypt(java.lang.String)
2.18   19.80  11.02   5.51    5.51   0.00   MED   RandomStringUtils.generate()
```

The runtime has to emit that jitdump, which **cannot be enabled on an already-running
process**. For the JVM, launch it with:

```bash
JVMTI=/usr/lib/linux-tools/$(uname -r)/libperf-jvmti.so
java -agentpath:$JVMTI -jar app.jar
```

Without the agent, `--jit` reports that no JIT-compiled code was found rather than
appearing to succeed.

> [!NOTE]
> The agent is the only requirement, and it is not version-gated: this is verified working
> on OpenJDK 8 and 21. Do **not** add `-XX:+DumpPerfMapAtExit`. That flag writes a
> `/tmp/perf-<pid>.map` giving method *names* only, which the injected jitdump already
> provides, and it does not exist on older JVMs — OpenJDK 8 refuses to start with
> `Unrecognized VM option 'DumpPerfMapAtExit'`.

##### Containerized Java (Spark, Flink, Kafka, any JVM in Docker)

This is the common deployment shape, and it needs care: the JVM is in a container but
`perf` must run on the host, and the two disagree about what paths mean.

The mechanism differs from the one the [`flamegraph` command uses for containerized
Java](#flamegraph-command). A flamegraph needs call stacks, which async-profiler supplies;
instruction analysis needs the machine code of each JIT-compiled method, which only the
perf JVMTI agent writes out. The two are not interchangeable, and neither can be attached
to a JVM that is already running.

Profile from the **host**, not inside the container. A container typically lacks
`CAP_PERFMON`, so `perf_event_open` is denied, and distro `perf` wrappers often cannot
find a build matching the host kernel. Container processes are visible from the host
anyway.

Three things must be arranged, none of which require rebuilding or recreating the
container:

**1. Get the agent into the container.** Use the host's agent, matched to the host `perf`:

```bash
docker cp /usr/lib/linux-tools-$(uname -r | cut -d- -f1-2)/libperf-jvmti.so \
          <container>:/opt/libperf-jvmti.so
```

**2. Load it at JVM launch and pick a jitdump directory.** Using Apache Spark as an example,
edit the configuration to include the following entries. Append to any existing JVM options
rather than adding a second entry for the same key — many frameworks keep only the last
value, so a duplicate entry silently discards the options already configured:

```properties
spark.executor.extraJavaOptions  <existing flags> -agentpath:/opt/libperf-jvmti.so
spark.executorEnv.JITDUMPDIR     /opt/jit
```

The agent cannot be attached to an already-running JVM, so your Java application must be
restarted.

**3. Make the jitdump readable on the host at the *same absolute path*.** `perf inject`
opens the path recorded in the mmap event verbatim, so a different host path will not work.
Symlink the container's directory into place:

```bash
MERGED=$(docker inspect -f '{{.GraphDriver.Data.MergedDir}}' <container>)
sudo ln -s "$MERGED/opt/jit" /opt/jit
```

Reading through the overlay is live, so methods compiled during the profiling window are
picked up. Then:

```bash
perfspect instructions --jit --duration 30 --top 200
```

Verify before trusting the output — `ls /opt/jit/.debug/jit/*/jit-*.dump` should list
files, and the report's **JIT Analysis** row should say how many methods were analyzed.

> [!WARNING]
> **Do not combine `--jit` with `--symfs`.** `perf inject` writes its per-method ELF
> images to host paths, while `--symfs` makes perf prefix every lookup with the container
> root, so those images are never found. PerfSpect warns when both are passed and says so
> in the report rather than appearing to succeed. If you need both views, collect twice:
> `--jit` for JIT-compiled code, and a separate `--symfs` run for native libraries that
> exist only inside the image.

A JVM also generates thousands of individually tiny symbols, so raise `--top` well above
the default for Java workloads; 200 is a reasonable starting point.

Two register-pressure tables are produced. **Register Pressure** has one row per compiled
instance, which is the ground truth. **Register Pressure by Symbol** collapses those into
one row per symbol, which matters for JIT workloads: each process compiles its own copy of
a method, and a tiered JIT recompiles hot methods, so a single Java method can occupy a
dozen rows that each look unremarkable.

The two metric families combine differently in that view: `HOT%` and `GSTK%` are shares of
the whole profile and are summed, while `STACK%`, `SPILL%` and the rest are shares of an
individual instance's own weight and are averaged, weighted by how hot each instance was.
Summing ten instances at ~10% `STACK%` would otherwise claim 100% stack traffic for a
symbol that has nothing of the sort.

An **APX Benefit Estimate** section is reported alongside them, projecting what Intel APX
might recover by scaling the observed GP spill cost and adding an uplift for code patterns
APX encodes more compactly (NDD, CCMP, PUSH2/POP2). It is derived from the same per-symbol
spill figures, so it needs no separate flag.

> [!NOTE]
> The estimate is a projection from a heuristic model, not a measurement. Its coefficients
> are carried over from the original register-pressure tool and have **not** been validated
> on APX hardware with an APX toolchain. Read it as a signal of whether a workload is worth
> investigating, not as a predicted speedup — the report states this alongside the number.
> When nothing could be annotated there is nothing to project from, and the section says so
> rather than reporting a 0% gain.

#### Config Command

The `config` command provides a method to view and change various system configuration parameters. Run [`perfspect config -h`](docs/perfspect_config.md) to view the parameters that can be modified.

> [!WARNING]
> Misconfiguring the system may cause it to stop functioning. In some cases, a reboot may be required to restore default settings.

Example:

```text
$ ./perfspect config --cores 24 --llc 2.0 --uncore-max 1.8
...
```

##### Recording Configuration

The current configuration can, optionally, be saved to a file using the `--record` flag. This creates a human-readable configuration file that can be used to restore settings later.

Example:

```text
$ ./perfspect config --tdp 300 --record
Configuration recorded to: perfspect_2025-12-01_14-30-45/gnr_config.txt
```

##### Restoring Configuration

The [`config restore`](docs/perfspect_config_restore.md) subcommand restores configuration from a previously recorded file. This is useful for reverting changes or applying a known-good configuration across multiple systems.

Example:

```text
$ ./perfspect config restore perfspect_2025-12-01_14-30-45/gnr_config.txt
Configuration settings to restore from perfspect_2025-12-01_14-30-45/gnr_config.txt:
  Cores per Socket    : 86
  L3 Cache            : 336
  Package Power / TDP : 350
  ...
Apply these configuration changes? [y/N]: y
...
```

Use the `--yes` flag to skip the confirmation prompt:

```text
./perfspect config restore perfspect_2025-12-01_14-30-45/gnr_config.txt --yes
```

> [!TIP]
> The restore command works with remote targets too. Use `--target` or `--targets` to restore configuration on remote systems.

### Common Command Options

#### Local vs. Remote Targets

By default, PerfSpect targets the local host, that is, the host where PerfSpect is running. Remote systems can also be targeted if they are reachable via SSH from the local host.

> [!IMPORTANT]
> Ensure the remote user has password-less sudo access (or root privileges) to fully utilize PerfSpect's capabilities.

To target a single remote system with a pre-configured private key:

```text
./perfspect report --target 192.168.1.42 --user fred --key ~/.ssh/fredkey
```

To target a single remote system with a password:

```text
./perfspect report --target 192.168.1.42 --user fred
fred@192.168.1.42's password: ******
```

To target more than one remote system, a YAML file with the necessary connection parameters is provided to PerfSpect. Refer to the example YAML file: [targets.yaml](targets.yaml).

```text
./perfspect report --targets mytargets.yaml
```

> [!NOTE]
> All PerfSpect commands support remote targets, but some command options are limited to the local target.

#### Output

##### Logging

By default, PerfSpect writes to a log file (perfspect.log) in the user's current working directory. Optionally, PerfSpect can direct logs to the local system's syslog daemon.

```text
./perfspect metrics --syslog
```

##### Report Files

By default, PerfSpect creates a unique directory in the user's current working directory to store output files. Users can specify a custom output directory with the --output flag.

```text
./perfspect telemetry --output /home/elaine/perfspect/telemetry
```

## Building PerfSpect from Source

> [!TIP]
> Skip the build. Pre-built PerfSpect releases are available in the repository's [Releases](https://github.com/intel/PerfSpect/releases). Download and extract perfspect.tgz.

### 1st Build

Use `builder/build.sh` to build the dependencies and the application in Docker containers with the required build environments. Ensure Docker is properly configured on your build system before running the script.

### Subsequent Builds

`make` builds the app. It assumes the dependencies have been built previously and that you have Go installed on your development system. See [go.mod](go.mod) for the minimum Go version.

