import datetime

from google.protobuf import duration_pb2 as _duration_pb2
from google.api import annotations_pb2 as _annotations_pb2
from xtcp_auth.v1 import xtcp_auth_pb2 as _xtcp_auth_pb2
from buf.validate import validate_pb2 as _validate_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class ListenerNetwork(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    LISTENER_NETWORK_UNSPECIFIED: _ClassVar[ListenerNetwork]
    LISTENER_NETWORK_TCP: _ClassVar[ListenerNetwork]
    LISTENER_NETWORK_UNIX: _ClassVar[ListenerNetwork]

class ListenerAuthMode(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    LISTENER_AUTH_MODE_UNSPECIFIED: _ClassVar[ListenerAuthMode]
    LISTENER_AUTH_MODE_DISABLED: _ClassVar[ListenerAuthMode]
    LISTENER_AUTH_MODE_RAW_TOKEN: _ClassVar[ListenerAuthMode]
    LISTENER_AUTH_MODE_HMAC_UTC_MINUTE: _ClassVar[ListenerAuthMode]

class EndpointClass(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    ENDPOINT_CLASS_UNSPECIFIED: _ClassVar[EndpointClass]
    ENDPOINT_CLASS_HEALTH: _ClassVar[EndpointClass]
    ENDPOINT_CLASS_METRICS: _ClassVar[EndpointClass]
    ENDPOINT_CLASS_METRICS_DETAIL: _ClassVar[EndpointClass]
    ENDPOINT_CLASS_IP: _ClassVar[EndpointClass]
    ENDPOINT_CLASS_DEBUG: _ClassVar[EndpointClass]
    ENDPOINT_CLASS_GRPC_READ: _ClassVar[EndpointClass]
    ENDPOINT_CLASS_GRPC_ADMIN: _ClassVar[EndpointClass]
LISTENER_NETWORK_UNSPECIFIED: ListenerNetwork
LISTENER_NETWORK_TCP: ListenerNetwork
LISTENER_NETWORK_UNIX: ListenerNetwork
LISTENER_AUTH_MODE_UNSPECIFIED: ListenerAuthMode
LISTENER_AUTH_MODE_DISABLED: ListenerAuthMode
LISTENER_AUTH_MODE_RAW_TOKEN: ListenerAuthMode
LISTENER_AUTH_MODE_HMAC_UTC_MINUTE: ListenerAuthMode
ENDPOINT_CLASS_UNSPECIFIED: EndpointClass
ENDPOINT_CLASS_HEALTH: EndpointClass
ENDPOINT_CLASS_METRICS: EndpointClass
ENDPOINT_CLASS_METRICS_DETAIL: EndpointClass
ENDPOINT_CLASS_IP: EndpointClass
ENDPOINT_CLASS_DEBUG: EndpointClass
ENDPOINT_CLASS_GRPC_READ: EndpointClass
ENDPOINT_CLASS_GRPC_ADMIN: EndpointClass

class GetRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetResponse(_message.Message):
    __slots__ = ("config",)
    CONFIG_FIELD_NUMBER: _ClassVar[int]
    config: XtcpConfig
    def __init__(self, config: _Optional[_Union[XtcpConfig, _Mapping]] = ...) -> None: ...

class SetRequest(_message.Message):
    __slots__ = ("config",)
    CONFIG_FIELD_NUMBER: _ClassVar[int]
    config: XtcpConfig
    def __init__(self, config: _Optional[_Union[XtcpConfig, _Mapping]] = ...) -> None: ...

class SetResponse(_message.Message):
    __slots__ = ("config",)
    CONFIG_FIELD_NUMBER: _ClassVar[int]
    config: XtcpConfig
    def __init__(self, config: _Optional[_Union[XtcpConfig, _Mapping]] = ...) -> None: ...

class SetPollFrequencyRequest(_message.Message):
    __slots__ = ("poll_frequency", "poll_timeout")
    POLL_FREQUENCY_FIELD_NUMBER: _ClassVar[int]
    POLL_TIMEOUT_FIELD_NUMBER: _ClassVar[int]
    poll_frequency: _duration_pb2.Duration
    poll_timeout: _duration_pb2.Duration
    def __init__(self, poll_frequency: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., poll_timeout: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ...) -> None: ...

class SetPollFrequencyResponse(_message.Message):
    __slots__ = ("config",)
    CONFIG_FIELD_NUMBER: _ClassVar[int]
    config: XtcpConfig
    def __init__(self, config: _Optional[_Union[XtcpConfig, _Mapping]] = ...) -> None: ...

class TriggerPollRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class TriggerPollResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class TriggerPollBurstRequest(_message.Message):
    __slots__ = ("count", "interval")
    COUNT_FIELD_NUMBER: _ClassVar[int]
    INTERVAL_FIELD_NUMBER: _ClassVar[int]
    count: int
    interval: _duration_pb2.Duration
    def __init__(self, count: _Optional[int] = ..., interval: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ...) -> None: ...

class TriggerPollBurstResponse(_message.Message):
    __slots__ = ("count", "interval")
    COUNT_FIELD_NUMBER: _ClassVar[int]
    INTERVAL_FIELD_NUMBER: _ClassVar[int]
    count: int
    interval: _duration_pb2.Duration
    def __init__(self, count: _Optional[int] = ..., interval: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ...) -> None: ...

class SetS3UploadRequest(_message.Message):
    __slots__ = ("s3_flush_interval", "s3_parquet_flush_threshold_bytes")
    S3_FLUSH_INTERVAL_FIELD_NUMBER: _ClassVar[int]
    S3_PARQUET_FLUSH_THRESHOLD_BYTES_FIELD_NUMBER: _ClassVar[int]
    s3_flush_interval: _duration_pb2.Duration
    s3_parquet_flush_threshold_bytes: int
    def __init__(self, s3_flush_interval: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., s3_parquet_flush_threshold_bytes: _Optional[int] = ...) -> None: ...

class SetS3UploadResponse(_message.Message):
    __slots__ = ("config",)
    CONFIG_FIELD_NUMBER: _ClassVar[int]
    config: XtcpConfig
    def __init__(self, config: _Optional[_Union[XtcpConfig, _Mapping]] = ...) -> None: ...

class SetEnvelopeFlushRequest(_message.Message):
    __slots__ = ("envelope_flush_threshold_bytes", "envelope_flush_threshold_rows")
    ENVELOPE_FLUSH_THRESHOLD_BYTES_FIELD_NUMBER: _ClassVar[int]
    ENVELOPE_FLUSH_THRESHOLD_ROWS_FIELD_NUMBER: _ClassVar[int]
    envelope_flush_threshold_bytes: int
    envelope_flush_threshold_rows: int
    def __init__(self, envelope_flush_threshold_bytes: _Optional[int] = ..., envelope_flush_threshold_rows: _Optional[int] = ...) -> None: ...

class SetEnvelopeFlushResponse(_message.Message):
    __slots__ = ("config",)
    CONFIG_FIELD_NUMBER: _ClassVar[int]
    config: XtcpConfig
    def __init__(self, config: _Optional[_Union[XtcpConfig, _Mapping]] = ...) -> None: ...

class ListenerEndpoint(_message.Message):
    __slots__ = ("network", "address", "unix_socket_mode", "unlink_stale_unix_socket", "max_connections", "accept_rate_per_second", "accept_burst")
    NETWORK_FIELD_NUMBER: _ClassVar[int]
    ADDRESS_FIELD_NUMBER: _ClassVar[int]
    UNIX_SOCKET_MODE_FIELD_NUMBER: _ClassVar[int]
    UNLINK_STALE_UNIX_SOCKET_FIELD_NUMBER: _ClassVar[int]
    MAX_CONNECTIONS_FIELD_NUMBER: _ClassVar[int]
    ACCEPT_RATE_PER_SECOND_FIELD_NUMBER: _ClassVar[int]
    ACCEPT_BURST_FIELD_NUMBER: _ClassVar[int]
    network: ListenerNetwork
    address: str
    unix_socket_mode: int
    unlink_stale_unix_socket: bool
    max_connections: int
    accept_rate_per_second: int
    accept_burst: int
    def __init__(self, network: _Optional[_Union[ListenerNetwork, str]] = ..., address: _Optional[str] = ..., unix_socket_mode: _Optional[int] = ..., unlink_stale_unix_socket: _Optional[bool] = ..., max_connections: _Optional[int] = ..., accept_rate_per_second: _Optional[int] = ..., accept_burst: _Optional[int] = ...) -> None: ...

class ListenerAuth(_message.Message):
    __slots__ = ("mode", "raw_token", "hmac_shared_key", "signed_token_skew_minutes", "failure_jitter_min", "failure_jitter_max", "raw_token_file", "hmac_shared_key_file")
    MODE_FIELD_NUMBER: _ClassVar[int]
    RAW_TOKEN_FIELD_NUMBER: _ClassVar[int]
    HMAC_SHARED_KEY_FIELD_NUMBER: _ClassVar[int]
    SIGNED_TOKEN_SKEW_MINUTES_FIELD_NUMBER: _ClassVar[int]
    FAILURE_JITTER_MIN_FIELD_NUMBER: _ClassVar[int]
    FAILURE_JITTER_MAX_FIELD_NUMBER: _ClassVar[int]
    RAW_TOKEN_FILE_FIELD_NUMBER: _ClassVar[int]
    HMAC_SHARED_KEY_FILE_FIELD_NUMBER: _ClassVar[int]
    mode: ListenerAuthMode
    raw_token: str
    hmac_shared_key: str
    signed_token_skew_minutes: int
    failure_jitter_min: _duration_pb2.Duration
    failure_jitter_max: _duration_pb2.Duration
    raw_token_file: str
    hmac_shared_key_file: str
    def __init__(self, mode: _Optional[_Union[ListenerAuthMode, str]] = ..., raw_token: _Optional[str] = ..., hmac_shared_key: _Optional[str] = ..., signed_token_skew_minutes: _Optional[int] = ..., failure_jitter_min: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., failure_jitter_max: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., raw_token_file: _Optional[str] = ..., hmac_shared_key_file: _Optional[str] = ...) -> None: ...

class Listener(_message.Message):
    __slots__ = ("name", "endpoint", "auth", "admin_auth", "serves")
    NAME_FIELD_NUMBER: _ClassVar[int]
    ENDPOINT_FIELD_NUMBER: _ClassVar[int]
    AUTH_FIELD_NUMBER: _ClassVar[int]
    ADMIN_AUTH_FIELD_NUMBER: _ClassVar[int]
    SERVES_FIELD_NUMBER: _ClassVar[int]
    name: str
    endpoint: ListenerEndpoint
    auth: ListenerAuth
    admin_auth: ListenerAuth
    serves: _containers.RepeatedScalarFieldContainer[EndpointClass]
    def __init__(self, name: _Optional[str] = ..., endpoint: _Optional[_Union[ListenerEndpoint, _Mapping]] = ..., auth: _Optional[_Union[ListenerAuth, _Mapping]] = ..., admin_auth: _Optional[_Union[ListenerAuth, _Mapping]] = ..., serves: _Optional[_Iterable[_Union[EndpointClass, str]]] = ...) -> None: ...

class LinkMonitorConfig(_message.Message):
    __slots__ = ("enable", "baseline_file", "settle", "resync", "stats_interval", "stats_include", "stats_exclude", "netstat_fields", "max_speed_exceptions", "metrics_core_include", "metrics_core_exclude", "metrics_all", "collection_mode", "watch_interval", "slow_interval", "on_demand_ttl", "on_demand_wait", "error_window", "flap_window", "error_classes", "error_exclude", "metrics_categories", "metrics_interface_paths", "metrics_all_path", "ip_paths", "ip_max_bytes", "ip_listen", "learn_deadline")
    ENABLE_FIELD_NUMBER: _ClassVar[int]
    BASELINE_FILE_FIELD_NUMBER: _ClassVar[int]
    SETTLE_FIELD_NUMBER: _ClassVar[int]
    RESYNC_FIELD_NUMBER: _ClassVar[int]
    STATS_INTERVAL_FIELD_NUMBER: _ClassVar[int]
    STATS_INCLUDE_FIELD_NUMBER: _ClassVar[int]
    STATS_EXCLUDE_FIELD_NUMBER: _ClassVar[int]
    NETSTAT_FIELDS_FIELD_NUMBER: _ClassVar[int]
    MAX_SPEED_EXCEPTIONS_FIELD_NUMBER: _ClassVar[int]
    METRICS_CORE_INCLUDE_FIELD_NUMBER: _ClassVar[int]
    METRICS_CORE_EXCLUDE_FIELD_NUMBER: _ClassVar[int]
    METRICS_ALL_FIELD_NUMBER: _ClassVar[int]
    COLLECTION_MODE_FIELD_NUMBER: _ClassVar[int]
    WATCH_INTERVAL_FIELD_NUMBER: _ClassVar[int]
    SLOW_INTERVAL_FIELD_NUMBER: _ClassVar[int]
    ON_DEMAND_TTL_FIELD_NUMBER: _ClassVar[int]
    ON_DEMAND_WAIT_FIELD_NUMBER: _ClassVar[int]
    ERROR_WINDOW_FIELD_NUMBER: _ClassVar[int]
    FLAP_WINDOW_FIELD_NUMBER: _ClassVar[int]
    ERROR_CLASSES_FIELD_NUMBER: _ClassVar[int]
    ERROR_EXCLUDE_FIELD_NUMBER: _ClassVar[int]
    METRICS_CATEGORIES_FIELD_NUMBER: _ClassVar[int]
    METRICS_INTERFACE_PATHS_FIELD_NUMBER: _ClassVar[int]
    METRICS_ALL_PATH_FIELD_NUMBER: _ClassVar[int]
    IP_PATHS_FIELD_NUMBER: _ClassVar[int]
    IP_MAX_BYTES_FIELD_NUMBER: _ClassVar[int]
    IP_LISTEN_FIELD_NUMBER: _ClassVar[int]
    LEARN_DEADLINE_FIELD_NUMBER: _ClassVar[int]
    enable: bool
    baseline_file: str
    settle: _duration_pb2.Duration
    resync: _duration_pb2.Duration
    stats_interval: _duration_pb2.Duration
    stats_include: str
    stats_exclude: str
    netstat_fields: str
    max_speed_exceptions: _containers.RepeatedScalarFieldContainer[str]
    metrics_core_include: str
    metrics_core_exclude: str
    metrics_all: bool
    collection_mode: str
    watch_interval: _duration_pb2.Duration
    slow_interval: _duration_pb2.Duration
    on_demand_ttl: _duration_pb2.Duration
    on_demand_wait: _duration_pb2.Duration
    error_window: _duration_pb2.Duration
    flap_window: _duration_pb2.Duration
    error_classes: str
    error_exclude: str
    metrics_categories: str
    metrics_interface_paths: bool
    metrics_all_path: str
    ip_paths: bool
    ip_max_bytes: int
    ip_listen: str
    learn_deadline: _duration_pb2.Duration
    def __init__(self, enable: _Optional[bool] = ..., baseline_file: _Optional[str] = ..., settle: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., resync: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., stats_interval: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., stats_include: _Optional[str] = ..., stats_exclude: _Optional[str] = ..., netstat_fields: _Optional[str] = ..., max_speed_exceptions: _Optional[_Iterable[str]] = ..., metrics_core_include: _Optional[str] = ..., metrics_core_exclude: _Optional[str] = ..., metrics_all: _Optional[bool] = ..., collection_mode: _Optional[str] = ..., watch_interval: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., slow_interval: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., on_demand_ttl: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., on_demand_wait: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., error_window: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., flap_window: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., error_classes: _Optional[str] = ..., error_exclude: _Optional[str] = ..., metrics_categories: _Optional[str] = ..., metrics_interface_paths: _Optional[bool] = ..., metrics_all_path: _Optional[str] = ..., ip_paths: _Optional[bool] = ..., ip_max_bytes: _Optional[int] = ..., ip_listen: _Optional[str] = ..., learn_deadline: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ...) -> None: ...

class XtcpConfig(_message.Message):
    __slots__ = ("nl_timeout_milliseconds", "poll_frequency", "poll_timeout", "poll_jitter_pct", "max_loops", "netlinkers", "netlinkers_done_chan_size", "nlmsg_seq", "packet_size", "packet_size_mply", "modulus", "enabled_deserializers", "io_uring", "io_uring_recv_batch_size", "io_uring_cqe_batch_size", "max_dump_bytes", "max_records_per_netns", "max_records_per_poll", "io_uring_sockstat_batch_size", "io_uring_sockstat_workers", "reconcile_frequency", "report_own_listener_sockets", "reconcile_before_poll", "max_netns", "reconcile_timeout", "max_netns_per_owner", "max_netns_adds_per_reconcile", "ns_discovery", "write_files", "capture_path", "dest_write_files", "debug_level", "debug_prometheus", "dest", "marshal_to", "csv_columns", "xtcp_proto_file", "envelope_flush_threshold_bytes", "envelope_flush_threshold_rows", "topic", "kafka_schema_url", "kafka_produce_timeout", "kafka_compression", "s3_endpoint", "s3_region", "s3_bucket", "s3_prefix", "s3_access_key", "s3_secret_key", "s3_skip_bucket_probe", "s3_allow_insecure", "s3_ca_file", "s3_parquet_flush_threshold_bytes", "s3_flush_interval", "s3_flush_jitter_pct", "s3_flush_threshold_jitter_pct", "s3_upload_max_attempts", "s3_upload_backoff_cap", "s3_queue_depth", "s3_max_buffered_bytes", "s3_spill_dir", "s3_spill_max_bytes", "tcp_write_timeout", "tcp_queue_depth", "tcp_max_buffered_bytes", "hostname", "location", "label", "tag", "daemon_version", "ipv4_ttl", "ipv6_hop_limit", "listener_auth", "prometheus_listener", "admin_listener_auth", "grpc_port", "grpc_listener", "listeners", "pyroscope_url", "pyroscope_app_name", "pyroscope_sample_hz", "pyroscope_upload_interval_sec", "resolve_container_id", "enrich_container_enable", "docker_socket_path", "enrich_lldp_enable", "lldpd_socket_path", "lldpd_version_hint", "enrich_nic_enable", "uplink_count", "uplink_interfaces", "populate_nsid", "enrich_asn_enable", "asn_db_path", "asn_refresh_interval", "ipmeta_bootstrap_path", "ipmeta_cache_path", "enrich_locality_enable", "locality_refresh_interval", "locality_events_enable", "link_monitor", "events_enable", "events_dest", "events_flush_interval_ms", "events_flush_threshold_rows", "events_flush_threshold_bytes")
    NL_TIMEOUT_MILLISECONDS_FIELD_NUMBER: _ClassVar[int]
    POLL_FREQUENCY_FIELD_NUMBER: _ClassVar[int]
    POLL_TIMEOUT_FIELD_NUMBER: _ClassVar[int]
    POLL_JITTER_PCT_FIELD_NUMBER: _ClassVar[int]
    MAX_LOOPS_FIELD_NUMBER: _ClassVar[int]
    NETLINKERS_FIELD_NUMBER: _ClassVar[int]
    NETLINKERS_DONE_CHAN_SIZE_FIELD_NUMBER: _ClassVar[int]
    NLMSG_SEQ_FIELD_NUMBER: _ClassVar[int]
    PACKET_SIZE_FIELD_NUMBER: _ClassVar[int]
    PACKET_SIZE_MPLY_FIELD_NUMBER: _ClassVar[int]
    MODULUS_FIELD_NUMBER: _ClassVar[int]
    ENABLED_DESERIALIZERS_FIELD_NUMBER: _ClassVar[int]
    IO_URING_FIELD_NUMBER: _ClassVar[int]
    IO_URING_RECV_BATCH_SIZE_FIELD_NUMBER: _ClassVar[int]
    IO_URING_CQE_BATCH_SIZE_FIELD_NUMBER: _ClassVar[int]
    MAX_DUMP_BYTES_FIELD_NUMBER: _ClassVar[int]
    MAX_RECORDS_PER_NETNS_FIELD_NUMBER: _ClassVar[int]
    MAX_RECORDS_PER_POLL_FIELD_NUMBER: _ClassVar[int]
    IO_URING_SOCKSTAT_BATCH_SIZE_FIELD_NUMBER: _ClassVar[int]
    IO_URING_SOCKSTAT_WORKERS_FIELD_NUMBER: _ClassVar[int]
    RECONCILE_FREQUENCY_FIELD_NUMBER: _ClassVar[int]
    REPORT_OWN_LISTENER_SOCKETS_FIELD_NUMBER: _ClassVar[int]
    RECONCILE_BEFORE_POLL_FIELD_NUMBER: _ClassVar[int]
    MAX_NETNS_FIELD_NUMBER: _ClassVar[int]
    RECONCILE_TIMEOUT_FIELD_NUMBER: _ClassVar[int]
    MAX_NETNS_PER_OWNER_FIELD_NUMBER: _ClassVar[int]
    MAX_NETNS_ADDS_PER_RECONCILE_FIELD_NUMBER: _ClassVar[int]
    NS_DISCOVERY_FIELD_NUMBER: _ClassVar[int]
    WRITE_FILES_FIELD_NUMBER: _ClassVar[int]
    CAPTURE_PATH_FIELD_NUMBER: _ClassVar[int]
    DEST_WRITE_FILES_FIELD_NUMBER: _ClassVar[int]
    DEBUG_LEVEL_FIELD_NUMBER: _ClassVar[int]
    DEBUG_PROMETHEUS_FIELD_NUMBER: _ClassVar[int]
    DEST_FIELD_NUMBER: _ClassVar[int]
    MARSHAL_TO_FIELD_NUMBER: _ClassVar[int]
    CSV_COLUMNS_FIELD_NUMBER: _ClassVar[int]
    XTCP_PROTO_FILE_FIELD_NUMBER: _ClassVar[int]
    ENVELOPE_FLUSH_THRESHOLD_BYTES_FIELD_NUMBER: _ClassVar[int]
    ENVELOPE_FLUSH_THRESHOLD_ROWS_FIELD_NUMBER: _ClassVar[int]
    TOPIC_FIELD_NUMBER: _ClassVar[int]
    KAFKA_SCHEMA_URL_FIELD_NUMBER: _ClassVar[int]
    KAFKA_PRODUCE_TIMEOUT_FIELD_NUMBER: _ClassVar[int]
    KAFKA_COMPRESSION_FIELD_NUMBER: _ClassVar[int]
    S3_ENDPOINT_FIELD_NUMBER: _ClassVar[int]
    S3_REGION_FIELD_NUMBER: _ClassVar[int]
    S3_BUCKET_FIELD_NUMBER: _ClassVar[int]
    S3_PREFIX_FIELD_NUMBER: _ClassVar[int]
    S3_ACCESS_KEY_FIELD_NUMBER: _ClassVar[int]
    S3_SECRET_KEY_FIELD_NUMBER: _ClassVar[int]
    S3_SKIP_BUCKET_PROBE_FIELD_NUMBER: _ClassVar[int]
    S3_ALLOW_INSECURE_FIELD_NUMBER: _ClassVar[int]
    S3_CA_FILE_FIELD_NUMBER: _ClassVar[int]
    S3_PARQUET_FLUSH_THRESHOLD_BYTES_FIELD_NUMBER: _ClassVar[int]
    S3_FLUSH_INTERVAL_FIELD_NUMBER: _ClassVar[int]
    S3_FLUSH_JITTER_PCT_FIELD_NUMBER: _ClassVar[int]
    S3_FLUSH_THRESHOLD_JITTER_PCT_FIELD_NUMBER: _ClassVar[int]
    S3_UPLOAD_MAX_ATTEMPTS_FIELD_NUMBER: _ClassVar[int]
    S3_UPLOAD_BACKOFF_CAP_FIELD_NUMBER: _ClassVar[int]
    S3_QUEUE_DEPTH_FIELD_NUMBER: _ClassVar[int]
    S3_MAX_BUFFERED_BYTES_FIELD_NUMBER: _ClassVar[int]
    S3_SPILL_DIR_FIELD_NUMBER: _ClassVar[int]
    S3_SPILL_MAX_BYTES_FIELD_NUMBER: _ClassVar[int]
    TCP_WRITE_TIMEOUT_FIELD_NUMBER: _ClassVar[int]
    TCP_QUEUE_DEPTH_FIELD_NUMBER: _ClassVar[int]
    TCP_MAX_BUFFERED_BYTES_FIELD_NUMBER: _ClassVar[int]
    HOSTNAME_FIELD_NUMBER: _ClassVar[int]
    LOCATION_FIELD_NUMBER: _ClassVar[int]
    LABEL_FIELD_NUMBER: _ClassVar[int]
    TAG_FIELD_NUMBER: _ClassVar[int]
    DAEMON_VERSION_FIELD_NUMBER: _ClassVar[int]
    IPV4_TTL_FIELD_NUMBER: _ClassVar[int]
    IPV6_HOP_LIMIT_FIELD_NUMBER: _ClassVar[int]
    LISTENER_AUTH_FIELD_NUMBER: _ClassVar[int]
    PROMETHEUS_LISTENER_FIELD_NUMBER: _ClassVar[int]
    ADMIN_LISTENER_AUTH_FIELD_NUMBER: _ClassVar[int]
    GRPC_PORT_FIELD_NUMBER: _ClassVar[int]
    GRPC_LISTENER_FIELD_NUMBER: _ClassVar[int]
    LISTENERS_FIELD_NUMBER: _ClassVar[int]
    PYROSCOPE_URL_FIELD_NUMBER: _ClassVar[int]
    PYROSCOPE_APP_NAME_FIELD_NUMBER: _ClassVar[int]
    PYROSCOPE_SAMPLE_HZ_FIELD_NUMBER: _ClassVar[int]
    PYROSCOPE_UPLOAD_INTERVAL_SEC_FIELD_NUMBER: _ClassVar[int]
    RESOLVE_CONTAINER_ID_FIELD_NUMBER: _ClassVar[int]
    ENRICH_CONTAINER_ENABLE_FIELD_NUMBER: _ClassVar[int]
    DOCKER_SOCKET_PATH_FIELD_NUMBER: _ClassVar[int]
    ENRICH_LLDP_ENABLE_FIELD_NUMBER: _ClassVar[int]
    LLDPD_SOCKET_PATH_FIELD_NUMBER: _ClassVar[int]
    LLDPD_VERSION_HINT_FIELD_NUMBER: _ClassVar[int]
    ENRICH_NIC_ENABLE_FIELD_NUMBER: _ClassVar[int]
    UPLINK_COUNT_FIELD_NUMBER: _ClassVar[int]
    UPLINK_INTERFACES_FIELD_NUMBER: _ClassVar[int]
    POPULATE_NSID_FIELD_NUMBER: _ClassVar[int]
    ENRICH_ASN_ENABLE_FIELD_NUMBER: _ClassVar[int]
    ASN_DB_PATH_FIELD_NUMBER: _ClassVar[int]
    ASN_REFRESH_INTERVAL_FIELD_NUMBER: _ClassVar[int]
    IPMETA_BOOTSTRAP_PATH_FIELD_NUMBER: _ClassVar[int]
    IPMETA_CACHE_PATH_FIELD_NUMBER: _ClassVar[int]
    ENRICH_LOCALITY_ENABLE_FIELD_NUMBER: _ClassVar[int]
    LOCALITY_REFRESH_INTERVAL_FIELD_NUMBER: _ClassVar[int]
    LOCALITY_EVENTS_ENABLE_FIELD_NUMBER: _ClassVar[int]
    LINK_MONITOR_FIELD_NUMBER: _ClassVar[int]
    EVENTS_ENABLE_FIELD_NUMBER: _ClassVar[int]
    EVENTS_DEST_FIELD_NUMBER: _ClassVar[int]
    EVENTS_FLUSH_INTERVAL_MS_FIELD_NUMBER: _ClassVar[int]
    EVENTS_FLUSH_THRESHOLD_ROWS_FIELD_NUMBER: _ClassVar[int]
    EVENTS_FLUSH_THRESHOLD_BYTES_FIELD_NUMBER: _ClassVar[int]
    nl_timeout_milliseconds: int
    poll_frequency: _duration_pb2.Duration
    poll_timeout: _duration_pb2.Duration
    poll_jitter_pct: int
    max_loops: int
    netlinkers: int
    netlinkers_done_chan_size: int
    nlmsg_seq: int
    packet_size: int
    packet_size_mply: int
    modulus: int
    enabled_deserializers: EnabledDeserializers
    io_uring: bool
    io_uring_recv_batch_size: int
    io_uring_cqe_batch_size: int
    max_dump_bytes: int
    max_records_per_netns: int
    max_records_per_poll: int
    io_uring_sockstat_batch_size: int
    io_uring_sockstat_workers: int
    reconcile_frequency: _duration_pb2.Duration
    report_own_listener_sockets: bool
    reconcile_before_poll: bool
    max_netns: int
    reconcile_timeout: _duration_pb2.Duration
    max_netns_per_owner: int
    max_netns_adds_per_reconcile: int
    ns_discovery: str
    write_files: int
    capture_path: str
    dest_write_files: int
    debug_level: int
    debug_prometheus: bool
    dest: str
    marshal_to: str
    csv_columns: str
    xtcp_proto_file: str
    envelope_flush_threshold_bytes: int
    envelope_flush_threshold_rows: int
    topic: str
    kafka_schema_url: str
    kafka_produce_timeout: _duration_pb2.Duration
    kafka_compression: str
    s3_endpoint: str
    s3_region: str
    s3_bucket: str
    s3_prefix: str
    s3_access_key: str
    s3_secret_key: str
    s3_skip_bucket_probe: bool
    s3_allow_insecure: bool
    s3_ca_file: str
    s3_parquet_flush_threshold_bytes: int
    s3_flush_interval: _duration_pb2.Duration
    s3_flush_jitter_pct: int
    s3_flush_threshold_jitter_pct: int
    s3_upload_max_attempts: int
    s3_upload_backoff_cap: _duration_pb2.Duration
    s3_queue_depth: int
    s3_max_buffered_bytes: int
    s3_spill_dir: str
    s3_spill_max_bytes: int
    tcp_write_timeout: _duration_pb2.Duration
    tcp_queue_depth: int
    tcp_max_buffered_bytes: int
    hostname: str
    location: str
    label: str
    tag: str
    daemon_version: str
    ipv4_ttl: int
    ipv6_hop_limit: int
    listener_auth: ListenerAuth
    prometheus_listener: ListenerEndpoint
    admin_listener_auth: ListenerAuth
    grpc_port: int
    grpc_listener: ListenerEndpoint
    listeners: _containers.RepeatedCompositeFieldContainer[Listener]
    pyroscope_url: str
    pyroscope_app_name: str
    pyroscope_sample_hz: int
    pyroscope_upload_interval_sec: int
    resolve_container_id: bool
    enrich_container_enable: bool
    docker_socket_path: str
    enrich_lldp_enable: bool
    lldpd_socket_path: str
    lldpd_version_hint: str
    enrich_nic_enable: bool
    uplink_count: int
    uplink_interfaces: _containers.RepeatedScalarFieldContainer[str]
    populate_nsid: bool
    enrich_asn_enable: bool
    asn_db_path: str
    asn_refresh_interval: _duration_pb2.Duration
    ipmeta_bootstrap_path: str
    ipmeta_cache_path: str
    enrich_locality_enable: bool
    locality_refresh_interval: _duration_pb2.Duration
    locality_events_enable: bool
    link_monitor: LinkMonitorConfig
    events_enable: bool
    events_dest: str
    events_flush_interval_ms: int
    events_flush_threshold_rows: int
    events_flush_threshold_bytes: int
    def __init__(self, nl_timeout_milliseconds: _Optional[int] = ..., poll_frequency: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., poll_timeout: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., poll_jitter_pct: _Optional[int] = ..., max_loops: _Optional[int] = ..., netlinkers: _Optional[int] = ..., netlinkers_done_chan_size: _Optional[int] = ..., nlmsg_seq: _Optional[int] = ..., packet_size: _Optional[int] = ..., packet_size_mply: _Optional[int] = ..., modulus: _Optional[int] = ..., enabled_deserializers: _Optional[_Union[EnabledDeserializers, _Mapping]] = ..., io_uring: _Optional[bool] = ..., io_uring_recv_batch_size: _Optional[int] = ..., io_uring_cqe_batch_size: _Optional[int] = ..., max_dump_bytes: _Optional[int] = ..., max_records_per_netns: _Optional[int] = ..., max_records_per_poll: _Optional[int] = ..., io_uring_sockstat_batch_size: _Optional[int] = ..., io_uring_sockstat_workers: _Optional[int] = ..., reconcile_frequency: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., report_own_listener_sockets: _Optional[bool] = ..., reconcile_before_poll: _Optional[bool] = ..., max_netns: _Optional[int] = ..., reconcile_timeout: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., max_netns_per_owner: _Optional[int] = ..., max_netns_adds_per_reconcile: _Optional[int] = ..., ns_discovery: _Optional[str] = ..., write_files: _Optional[int] = ..., capture_path: _Optional[str] = ..., dest_write_files: _Optional[int] = ..., debug_level: _Optional[int] = ..., debug_prometheus: _Optional[bool] = ..., dest: _Optional[str] = ..., marshal_to: _Optional[str] = ..., csv_columns: _Optional[str] = ..., xtcp_proto_file: _Optional[str] = ..., envelope_flush_threshold_bytes: _Optional[int] = ..., envelope_flush_threshold_rows: _Optional[int] = ..., topic: _Optional[str] = ..., kafka_schema_url: _Optional[str] = ..., kafka_produce_timeout: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., kafka_compression: _Optional[str] = ..., s3_endpoint: _Optional[str] = ..., s3_region: _Optional[str] = ..., s3_bucket: _Optional[str] = ..., s3_prefix: _Optional[str] = ..., s3_access_key: _Optional[str] = ..., s3_secret_key: _Optional[str] = ..., s3_skip_bucket_probe: _Optional[bool] = ..., s3_allow_insecure: _Optional[bool] = ..., s3_ca_file: _Optional[str] = ..., s3_parquet_flush_threshold_bytes: _Optional[int] = ..., s3_flush_interval: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., s3_flush_jitter_pct: _Optional[int] = ..., s3_flush_threshold_jitter_pct: _Optional[int] = ..., s3_upload_max_attempts: _Optional[int] = ..., s3_upload_backoff_cap: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., s3_queue_depth: _Optional[int] = ..., s3_max_buffered_bytes: _Optional[int] = ..., s3_spill_dir: _Optional[str] = ..., s3_spill_max_bytes: _Optional[int] = ..., tcp_write_timeout: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., tcp_queue_depth: _Optional[int] = ..., tcp_max_buffered_bytes: _Optional[int] = ..., hostname: _Optional[str] = ..., location: _Optional[str] = ..., label: _Optional[str] = ..., tag: _Optional[str] = ..., daemon_version: _Optional[str] = ..., ipv4_ttl: _Optional[int] = ..., ipv6_hop_limit: _Optional[int] = ..., listener_auth: _Optional[_Union[ListenerAuth, _Mapping]] = ..., prometheus_listener: _Optional[_Union[ListenerEndpoint, _Mapping]] = ..., admin_listener_auth: _Optional[_Union[ListenerAuth, _Mapping]] = ..., grpc_port: _Optional[int] = ..., grpc_listener: _Optional[_Union[ListenerEndpoint, _Mapping]] = ..., listeners: _Optional[_Iterable[_Union[Listener, _Mapping]]] = ..., pyroscope_url: _Optional[str] = ..., pyroscope_app_name: _Optional[str] = ..., pyroscope_sample_hz: _Optional[int] = ..., pyroscope_upload_interval_sec: _Optional[int] = ..., resolve_container_id: _Optional[bool] = ..., enrich_container_enable: _Optional[bool] = ..., docker_socket_path: _Optional[str] = ..., enrich_lldp_enable: _Optional[bool] = ..., lldpd_socket_path: _Optional[str] = ..., lldpd_version_hint: _Optional[str] = ..., enrich_nic_enable: _Optional[bool] = ..., uplink_count: _Optional[int] = ..., uplink_interfaces: _Optional[_Iterable[str]] = ..., populate_nsid: _Optional[bool] = ..., enrich_asn_enable: _Optional[bool] = ..., asn_db_path: _Optional[str] = ..., asn_refresh_interval: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., ipmeta_bootstrap_path: _Optional[str] = ..., ipmeta_cache_path: _Optional[str] = ..., enrich_locality_enable: _Optional[bool] = ..., locality_refresh_interval: _Optional[_Union[datetime.timedelta, _duration_pb2.Duration, _Mapping]] = ..., locality_events_enable: _Optional[bool] = ..., link_monitor: _Optional[_Union[LinkMonitorConfig, _Mapping]] = ..., events_enable: _Optional[bool] = ..., events_dest: _Optional[str] = ..., events_flush_interval_ms: _Optional[int] = ..., events_flush_threshold_rows: _Optional[int] = ..., events_flush_threshold_bytes: _Optional[int] = ...) -> None: ...

class EnabledDeserializers(_message.Message):
    __slots__ = ("enabled",)
    class EnabledEntry(_message.Message):
        __slots__ = ("key", "value")
        KEY_FIELD_NUMBER: _ClassVar[int]
        VALUE_FIELD_NUMBER: _ClassVar[int]
        key: str
        value: bool
        def __init__(self, key: _Optional[str] = ..., value: _Optional[bool] = ...) -> None: ...
    ENABLED_FIELD_NUMBER: _ClassVar[int]
    enabled: _containers.ScalarMap[str, bool]
    def __init__(self, enabled: _Optional[_Mapping[str, bool]] = ...) -> None: ...
