// This is a generated file - do not edit.
//
// Generated from xtcp_config/v1/xtcp_config.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;
import 'package:protobuf/well_known_types/google/protobuf/duration.pb.dart'
    as $1;

import 'xtcp_config.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'xtcp_config.pbenum.dart';

class GetRequest extends $pb.GeneratedMessage {
  factory GetRequest() => GetRequest._();

  GetRequest._();

  factory GetRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetRequest()..mergeFromBuffer(data, registry);
  factory GetRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: GetRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetRequest copyWith(void Function(GetRequest) updates) =>
      super.copyWith((message) => updates(message as GetRequest)) as GetRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetRequest() / GetRequest.new instead')
  static GetRequest create() => GetRequest._();
  static $pb.GeneratedMessage $_createMessage() => GetRequest._();
  @$core.override
  GetRequest createEmptyInstance() => GetRequest._();
  @$core.pragma('dart2js:noInline')
  static GetRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetRequest>(GetRequest.$_createMessage);
  static GetRequest? _defaultInstance;
}

class GetResponse extends $pb.GeneratedMessage {
  factory GetResponse({
    XtcpConfig? config,
  }) {
    final result = GetResponse._();
    if (config != null) result.config = config;
    return result;
  }

  GetResponse._();

  factory GetResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetResponse()..mergeFromBuffer(data, registry);
  factory GetResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      GetResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: GetResponse.$_createMessage)
    ..aOM<XtcpConfig>(1, _omitFieldNames ? '' : 'config',
        subBuilder: XtcpConfig.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetResponse copyWith(void Function(GetResponse) updates) =>
      super.copyWith((message) => updates(message as GetResponse))
          as GetResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use GetResponse() / GetResponse.new instead')
  static GetResponse create() => GetResponse._();
  static $pb.GeneratedMessage $_createMessage() => GetResponse._();
  @$core.override
  GetResponse createEmptyInstance() => GetResponse._();
  @$core.pragma('dart2js:noInline')
  static GetResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<GetResponse>(
          GetResponse.$_createMessage);
  static GetResponse? _defaultInstance;

  @$pb.TagNumber(1)
  XtcpConfig get config => $_getN(0);
  @$pb.TagNumber(1)
  set config(XtcpConfig value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasConfig() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfig() => $_clearField(1);
  @$pb.TagNumber(1)
  XtcpConfig ensureConfig() => $_ensure(0);
}

class SetRequest extends $pb.GeneratedMessage {
  factory SetRequest({
    XtcpConfig? config,
  }) {
    final result = SetRequest._();
    if (config != null) result.config = config;
    return result;
  }

  SetRequest._();

  factory SetRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetRequest()..mergeFromBuffer(data, registry);
  factory SetRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: SetRequest.$_createMessage)
    ..aOM<XtcpConfig>(1, _omitFieldNames ? '' : 'config',
        subBuilder: XtcpConfig.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetRequest copyWith(void Function(SetRequest) updates) =>
      super.copyWith((message) => updates(message as SetRequest)) as SetRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SetRequest() / SetRequest.new instead')
  static SetRequest create() => SetRequest._();
  static $pb.GeneratedMessage $_createMessage() => SetRequest._();
  @$core.override
  SetRequest createEmptyInstance() => SetRequest._();
  @$core.pragma('dart2js:noInline')
  static SetRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetRequest>(SetRequest.$_createMessage);
  static SetRequest? _defaultInstance;

  @$pb.TagNumber(1)
  XtcpConfig get config => $_getN(0);
  @$pb.TagNumber(1)
  set config(XtcpConfig value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasConfig() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfig() => $_clearField(1);
  @$pb.TagNumber(1)
  XtcpConfig ensureConfig() => $_ensure(0);
}

class SetResponse extends $pb.GeneratedMessage {
  factory SetResponse({
    XtcpConfig? config,
  }) {
    final result = SetResponse._();
    if (config != null) result.config = config;
    return result;
  }

  SetResponse._();

  factory SetResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetResponse()..mergeFromBuffer(data, registry);
  factory SetResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: SetResponse.$_createMessage)
    ..aOM<XtcpConfig>(1, _omitFieldNames ? '' : 'config',
        subBuilder: XtcpConfig.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetResponse copyWith(void Function(SetResponse) updates) =>
      super.copyWith((message) => updates(message as SetResponse))
          as SetResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SetResponse() / SetResponse.new instead')
  static SetResponse create() => SetResponse._();
  static $pb.GeneratedMessage $_createMessage() => SetResponse._();
  @$core.override
  SetResponse createEmptyInstance() => SetResponse._();
  @$core.pragma('dart2js:noInline')
  static SetResponse getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<SetResponse>(
          SetResponse.$_createMessage);
  static SetResponse? _defaultInstance;

  @$pb.TagNumber(1)
  XtcpConfig get config => $_getN(0);
  @$pb.TagNumber(1)
  set config(XtcpConfig value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasConfig() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfig() => $_clearField(1);
  @$pb.TagNumber(1)
  XtcpConfig ensureConfig() => $_ensure(0);
}

class SetPollFrequencyRequest extends $pb.GeneratedMessage {
  factory SetPollFrequencyRequest({
    $1.Duration? pollFrequency,
    $1.Duration? pollTimeout,
  }) {
    final result = SetPollFrequencyRequest._();
    if (pollFrequency != null) result.pollFrequency = pollFrequency;
    if (pollTimeout != null) result.pollTimeout = pollTimeout;
    return result;
  }

  SetPollFrequencyRequest._();

  factory SetPollFrequencyRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetPollFrequencyRequest()..mergeFromBuffer(data, registry);
  factory SetPollFrequencyRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetPollFrequencyRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetPollFrequencyRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: SetPollFrequencyRequest.$_createMessage)
    ..aOM<$1.Duration>(20, _omitFieldNames ? '' : 'pollFrequency',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(30, _omitFieldNames ? '' : 'pollTimeout',
        subBuilder: $1.Duration.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetPollFrequencyRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetPollFrequencyRequest copyWith(
          void Function(SetPollFrequencyRequest) updates) =>
      super.copyWith((message) => updates(message as SetPollFrequencyRequest))
          as SetPollFrequencyRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SetPollFrequencyRequest() / SetPollFrequencyRequest.new instead')
  static SetPollFrequencyRequest create() => SetPollFrequencyRequest._();
  static $pb.GeneratedMessage $_createMessage() => SetPollFrequencyRequest._();
  @$core.override
  SetPollFrequencyRequest createEmptyInstance() => SetPollFrequencyRequest._();
  @$core.pragma('dart2js:noInline')
  static SetPollFrequencyRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetPollFrequencyRequest>(
          SetPollFrequencyRequest.$_createMessage);
  static SetPollFrequencyRequest? _defaultInstance;

  /// Poll frequency
  /// This is how often xtcp sends the netlink dump request
  /// Recommend not too frequently, so maybe 30s or 60s
  /// The 1 s floor is the fastest cadence xtcp2 honors: the poll loop's
  /// amplification (records/s track the cadence) is bounded by it, and it
  /// matches TriggerPollBurst.interval's floor.
  /// https://pkg.go.dev/google.golang.org/protobuf/types/known/durationpb
  @$pb.TagNumber(20)
  $1.Duration get pollFrequency => $_getN(0);
  @$pb.TagNumber(20)
  set pollFrequency($1.Duration value) => $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasPollFrequency() => $_has(0);
  @$pb.TagNumber(20)
  void clearPollFrequency() => $_clearField(20);
  @$pb.TagNumber(20)
  $1.Duration ensurePollFrequency() => $_ensure(0);

  /// Poll timeout per name space
  /// Must be less than the poll frequency
  @$pb.TagNumber(30)
  $1.Duration get pollTimeout => $_getN(1);
  @$pb.TagNumber(30)
  set pollTimeout($1.Duration value) => $_setField(30, value);
  @$pb.TagNumber(30)
  $core.bool hasPollTimeout() => $_has(1);
  @$pb.TagNumber(30)
  void clearPollTimeout() => $_clearField(30);
  @$pb.TagNumber(30)
  $1.Duration ensurePollTimeout() => $_ensure(1);
}

class SetPollFrequencyResponse extends $pb.GeneratedMessage {
  factory SetPollFrequencyResponse({
    XtcpConfig? config,
  }) {
    final result = SetPollFrequencyResponse._();
    if (config != null) result.config = config;
    return result;
  }

  SetPollFrequencyResponse._();

  factory SetPollFrequencyResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetPollFrequencyResponse()..mergeFromBuffer(data, registry);
  factory SetPollFrequencyResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetPollFrequencyResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetPollFrequencyResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: SetPollFrequencyResponse.$_createMessage)
    ..aOM<XtcpConfig>(1, _omitFieldNames ? '' : 'config',
        subBuilder: XtcpConfig.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetPollFrequencyResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetPollFrequencyResponse copyWith(
          void Function(SetPollFrequencyResponse) updates) =>
      super.copyWith((message) => updates(message as SetPollFrequencyResponse))
          as SetPollFrequencyResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SetPollFrequencyResponse() / SetPollFrequencyResponse.new instead')
  static SetPollFrequencyResponse create() => SetPollFrequencyResponse._();
  static $pb.GeneratedMessage $_createMessage() => SetPollFrequencyResponse._();
  @$core.override
  SetPollFrequencyResponse createEmptyInstance() =>
      SetPollFrequencyResponse._();
  @$core.pragma('dart2js:noInline')
  static SetPollFrequencyResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetPollFrequencyResponse>(
          SetPollFrequencyResponse.$_createMessage);
  static SetPollFrequencyResponse? _defaultInstance;

  @$pb.TagNumber(1)
  XtcpConfig get config => $_getN(0);
  @$pb.TagNumber(1)
  set config(XtcpConfig value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasConfig() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfig() => $_clearField(1);
  @$pb.TagNumber(1)
  XtcpConfig ensureConfig() => $_ensure(0);
}

class TriggerPollRequest extends $pb.GeneratedMessage {
  factory TriggerPollRequest() => TriggerPollRequest._();

  TriggerPollRequest._();

  factory TriggerPollRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TriggerPollRequest()..mergeFromBuffer(data, registry);
  factory TriggerPollRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TriggerPollRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TriggerPollRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: TriggerPollRequest.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TriggerPollRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TriggerPollRequest copyWith(void Function(TriggerPollRequest) updates) =>
      super.copyWith((message) => updates(message as TriggerPollRequest))
          as TriggerPollRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use TriggerPollRequest() / TriggerPollRequest.new instead')
  static TriggerPollRequest create() => TriggerPollRequest._();
  static $pb.GeneratedMessage $_createMessage() => TriggerPollRequest._();
  @$core.override
  TriggerPollRequest createEmptyInstance() => TriggerPollRequest._();
  @$core.pragma('dart2js:noInline')
  static TriggerPollRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TriggerPollRequest>(
          TriggerPollRequest.$_createMessage);
  static TriggerPollRequest? _defaultInstance;
}

class TriggerPollResponse extends $pb.GeneratedMessage {
  factory TriggerPollResponse() => TriggerPollResponse._();

  TriggerPollResponse._();

  factory TriggerPollResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TriggerPollResponse()..mergeFromBuffer(data, registry);
  factory TriggerPollResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TriggerPollResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TriggerPollResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: TriggerPollResponse.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TriggerPollResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TriggerPollResponse copyWith(void Function(TriggerPollResponse) updates) =>
      super.copyWith((message) => updates(message as TriggerPollResponse))
          as TriggerPollResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use TriggerPollResponse() / TriggerPollResponse.new instead')
  static TriggerPollResponse create() => TriggerPollResponse._();
  static $pb.GeneratedMessage $_createMessage() => TriggerPollResponse._();
  @$core.override
  TriggerPollResponse createEmptyInstance() => TriggerPollResponse._();
  @$core.pragma('dart2js:noInline')
  static TriggerPollResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TriggerPollResponse>(
          TriggerPollResponse.$_createMessage);
  static TriggerPollResponse? _defaultInstance;
}

class TriggerPollBurstRequest extends $pb.GeneratedMessage {
  factory TriggerPollBurstRequest({
    $core.int? count,
    $1.Duration? interval,
  }) {
    final result = TriggerPollBurstRequest._();
    if (count != null) result.count = count;
    if (interval != null) result.interval = interval;
    return result;
  }

  TriggerPollBurstRequest._();

  factory TriggerPollBurstRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TriggerPollBurstRequest()..mergeFromBuffer(data, registry);
  factory TriggerPollBurstRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TriggerPollBurstRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TriggerPollBurstRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: TriggerPollBurstRequest.$_createMessage)
    ..aI(10, _omitFieldNames ? '' : 'count', fieldType: $pb.PbFieldType.OU3)
    ..aOM<$1.Duration>(20, _omitFieldNames ? '' : 'interval',
        subBuilder: $1.Duration.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TriggerPollBurstRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TriggerPollBurstRequest copyWith(
          void Function(TriggerPollBurstRequest) updates) =>
      super.copyWith((message) => updates(message as TriggerPollBurstRequest))
          as TriggerPollBurstRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use TriggerPollBurstRequest() / TriggerPollBurstRequest.new instead')
  static TriggerPollBurstRequest create() => TriggerPollBurstRequest._();
  static $pb.GeneratedMessage $_createMessage() => TriggerPollBurstRequest._();
  @$core.override
  TriggerPollBurstRequest createEmptyInstance() => TriggerPollBurstRequest._();
  @$core.pragma('dart2js:noInline')
  static TriggerPollBurstRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TriggerPollBurstRequest>(
          TriggerPollBurstRequest.$_createMessage);
  static TriggerPollBurstRequest? _defaultInstance;

  /// Number of polls to fire in the burst.
  @$pb.TagNumber(10)
  $core.int get count => $_getIZ(0);
  @$pb.TagNumber(10)
  set count($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(10)
  $core.bool hasCount() => $_has(0);
  @$pb.TagNumber(10)
  void clearCount() => $_clearField(10);

  /// Spacing between consecutive polls. Must exceed the running
  /// poll_timeout so each poll completes before the next fires; the
  /// handler additionally rejects interval <= poll_timeout at runtime.
  @$pb.TagNumber(20)
  $1.Duration get interval => $_getN(1);
  @$pb.TagNumber(20)
  set interval($1.Duration value) => $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasInterval() => $_has(1);
  @$pb.TagNumber(20)
  void clearInterval() => $_clearField(20);
  @$pb.TagNumber(20)
  $1.Duration ensureInterval() => $_ensure(1);
}

class TriggerPollBurstResponse extends $pb.GeneratedMessage {
  factory TriggerPollBurstResponse({
    $core.int? count,
    $1.Duration? interval,
  }) {
    final result = TriggerPollBurstResponse._();
    if (count != null) result.count = count;
    if (interval != null) result.interval = interval;
    return result;
  }

  TriggerPollBurstResponse._();

  factory TriggerPollBurstResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TriggerPollBurstResponse()..mergeFromBuffer(data, registry);
  factory TriggerPollBurstResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      TriggerPollBurstResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TriggerPollBurstResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: TriggerPollBurstResponse.$_createMessage)
    ..aI(10, _omitFieldNames ? '' : 'count', fieldType: $pb.PbFieldType.OU3)
    ..aOM<$1.Duration>(20, _omitFieldNames ? '' : 'interval',
        subBuilder: $1.Duration.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TriggerPollBurstResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TriggerPollBurstResponse copyWith(
          void Function(TriggerPollBurstResponse) updates) =>
      super.copyWith((message) => updates(message as TriggerPollBurstResponse))
          as TriggerPollBurstResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use TriggerPollBurstResponse() / TriggerPollBurstResponse.new instead')
  static TriggerPollBurstResponse create() => TriggerPollBurstResponse._();
  static $pb.GeneratedMessage $_createMessage() => TriggerPollBurstResponse._();
  @$core.override
  TriggerPollBurstResponse createEmptyInstance() =>
      TriggerPollBurstResponse._();
  @$core.pragma('dart2js:noInline')
  static TriggerPollBurstResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TriggerPollBurstResponse>(
          TriggerPollBurstResponse.$_createMessage);
  static TriggerPollBurstResponse? _defaultInstance;

  /// Echo of the accepted burst parameters (operator confirmation).
  @$pb.TagNumber(10)
  $core.int get count => $_getIZ(0);
  @$pb.TagNumber(10)
  set count($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(10)
  $core.bool hasCount() => $_has(0);
  @$pb.TagNumber(10)
  void clearCount() => $_clearField(10);

  @$pb.TagNumber(20)
  $1.Duration get interval => $_getN(1);
  @$pb.TagNumber(20)
  set interval($1.Duration value) => $_setField(20, value);
  @$pb.TagNumber(20)
  $core.bool hasInterval() => $_has(1);
  @$pb.TagNumber(20)
  void clearInterval() => $_clearField(20);
  @$pb.TagNumber(20)
  $1.Duration ensureInterval() => $_ensure(1);
}

class SetS3UploadRequest extends $pb.GeneratedMessage {
  factory SetS3UploadRequest({
    $1.Duration? s3FlushInterval,
    $core.int? s3ParquetFlushThresholdBytes,
  }) {
    final result = SetS3UploadRequest._();
    if (s3FlushInterval != null) result.s3FlushInterval = s3FlushInterval;
    if (s3ParquetFlushThresholdBytes != null)
      result.s3ParquetFlushThresholdBytes = s3ParquetFlushThresholdBytes;
    return result;
  }

  SetS3UploadRequest._();

  factory SetS3UploadRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetS3UploadRequest()..mergeFromBuffer(data, registry);
  factory SetS3UploadRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetS3UploadRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetS3UploadRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: SetS3UploadRequest.$_createMessage)
    ..aOM<$1.Duration>(10, _omitFieldNames ? '' : 's3FlushInterval',
        subBuilder: $1.Duration.$_createMessage)
    ..aI(20, _omitFieldNames ? '' : 's3ParquetFlushThresholdBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetS3UploadRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetS3UploadRequest copyWith(void Function(SetS3UploadRequest) updates) =>
      super.copyWith((message) => updates(message as SetS3UploadRequest))
          as SetS3UploadRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use SetS3UploadRequest() / SetS3UploadRequest.new instead')
  static SetS3UploadRequest create() => SetS3UploadRequest._();
  static $pb.GeneratedMessage $_createMessage() => SetS3UploadRequest._();
  @$core.override
  SetS3UploadRequest createEmptyInstance() => SetS3UploadRequest._();
  @$core.pragma('dart2js:noInline')
  static SetS3UploadRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetS3UploadRequest>(
          SetS3UploadRequest.$_createMessage);
  static SetS3UploadRequest? _defaultInstance;

  /// New s3parquet staleness-flush timer. Optional; omit (or leave unset)
  /// to leave the timer unchanged. 0 = derive as max(poll_frequency, 30m).
  @$pb.TagNumber(10)
  $1.Duration get s3FlushInterval => $_getN(0);
  @$pb.TagNumber(10)
  set s3FlushInterval($1.Duration value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasS3FlushInterval() => $_has(0);
  @$pb.TagNumber(10)
  void clearS3FlushInterval() => $_clearField(10);
  @$pb.TagNumber(10)
  $1.Duration ensureS3FlushInterval() => $_ensure(0);

  /// New s3parquet byte-cap threshold before the worker finalizes and
  /// uploads an object. Optional; omit to leave unchanged. Takes effect on
  /// the next parquet object. 0 = default (63 MiB).
  @$pb.TagNumber(20)
  $core.int get s3ParquetFlushThresholdBytes => $_getIZ(1);
  @$pb.TagNumber(20)
  set s3ParquetFlushThresholdBytes($core.int value) =>
      $_setUnsignedInt32(1, value);
  @$pb.TagNumber(20)
  $core.bool hasS3ParquetFlushThresholdBytes() => $_has(1);
  @$pb.TagNumber(20)
  void clearS3ParquetFlushThresholdBytes() => $_clearField(20);
}

class SetS3UploadResponse extends $pb.GeneratedMessage {
  factory SetS3UploadResponse({
    XtcpConfig? config,
  }) {
    final result = SetS3UploadResponse._();
    if (config != null) result.config = config;
    return result;
  }

  SetS3UploadResponse._();

  factory SetS3UploadResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetS3UploadResponse()..mergeFromBuffer(data, registry);
  factory SetS3UploadResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetS3UploadResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetS3UploadResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: SetS3UploadResponse.$_createMessage)
    ..aOM<XtcpConfig>(1, _omitFieldNames ? '' : 'config',
        subBuilder: XtcpConfig.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetS3UploadResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetS3UploadResponse copyWith(void Function(SetS3UploadResponse) updates) =>
      super.copyWith((message) => updates(message as SetS3UploadResponse))
          as SetS3UploadResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core
      .Deprecated('Use SetS3UploadResponse() / SetS3UploadResponse.new instead')
  static SetS3UploadResponse create() => SetS3UploadResponse._();
  static $pb.GeneratedMessage $_createMessage() => SetS3UploadResponse._();
  @$core.override
  SetS3UploadResponse createEmptyInstance() => SetS3UploadResponse._();
  @$core.pragma('dart2js:noInline')
  static SetS3UploadResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetS3UploadResponse>(
          SetS3UploadResponse.$_createMessage);
  static SetS3UploadResponse? _defaultInstance;

  @$pb.TagNumber(1)
  XtcpConfig get config => $_getN(0);
  @$pb.TagNumber(1)
  set config(XtcpConfig value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasConfig() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfig() => $_clearField(1);
  @$pb.TagNumber(1)
  XtcpConfig ensureConfig() => $_ensure(0);
}

class SetEnvelopeFlushRequest extends $pb.GeneratedMessage {
  factory SetEnvelopeFlushRequest({
    $core.int? envelopeFlushThresholdBytes,
    $core.int? envelopeFlushThresholdRows,
  }) {
    final result = SetEnvelopeFlushRequest._();
    if (envelopeFlushThresholdBytes != null)
      result.envelopeFlushThresholdBytes = envelopeFlushThresholdBytes;
    if (envelopeFlushThresholdRows != null)
      result.envelopeFlushThresholdRows = envelopeFlushThresholdRows;
    return result;
  }

  SetEnvelopeFlushRequest._();

  factory SetEnvelopeFlushRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetEnvelopeFlushRequest()..mergeFromBuffer(data, registry);
  factory SetEnvelopeFlushRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetEnvelopeFlushRequest()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetEnvelopeFlushRequest',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: SetEnvelopeFlushRequest.$_createMessage)
    ..aI(10, _omitFieldNames ? '' : 'envelopeFlushThresholdBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(20, _omitFieldNames ? '' : 'envelopeFlushThresholdRows',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetEnvelopeFlushRequest clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetEnvelopeFlushRequest copyWith(
          void Function(SetEnvelopeFlushRequest) updates) =>
      super.copyWith((message) => updates(message as SetEnvelopeFlushRequest))
          as SetEnvelopeFlushRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SetEnvelopeFlushRequest() / SetEnvelopeFlushRequest.new instead')
  static SetEnvelopeFlushRequest create() => SetEnvelopeFlushRequest._();
  static $pb.GeneratedMessage $_createMessage() => SetEnvelopeFlushRequest._();
  @$core.override
  SetEnvelopeFlushRequest createEmptyInstance() => SetEnvelopeFlushRequest._();
  @$core.pragma('dart2js:noInline')
  static SetEnvelopeFlushRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetEnvelopeFlushRequest>(
          SetEnvelopeFlushRequest.$_createMessage);
  static SetEnvelopeFlushRequest? _defaultInstance;

  /// New uncompressed byte cap for the in-flight protobufList envelope.
  /// Optional; omit (0) to leave unchanged. Takes effect on the next
  /// appended record. 0 = default (768 KiB). Bounded: 64 MiB — the cap
  /// is a safety net against huge records, not a batch size, and no
  /// deployment can mean a bigger one (#340; the Go belt beside this rule
  /// is EnvelopeFlushThresholdBytesMaxCst).
  @$pb.TagNumber(10)
  $core.int get envelopeFlushThresholdBytes => $_getIZ(0);
  @$pb.TagNumber(10)
  set envelopeFlushThresholdBytes($core.int value) =>
      $_setUnsignedInt32(0, value);
  @$pb.TagNumber(10)
  $core.bool hasEnvelopeFlushThresholdBytes() => $_has(0);
  @$pb.TagNumber(10)
  void clearEnvelopeFlushThresholdBytes() => $_clearField(10);

  /// New row-count cap for the in-flight protobufList envelope. Optional;
  /// omit (0) to leave unchanged. Takes effect on the next appended
  /// record. 0 = default (10000). Bounded: 1,000,000 rows — the default
  /// aligns with ClickHouse's kafka_max_rows_per_message (an envelope
  /// above the consumer's setting forces a split), and no deployment can
  /// mean 4 billion (#340; the Go belt is EnvelopeFlushThresholdRowsMaxCst).
  @$pb.TagNumber(20)
  $core.int get envelopeFlushThresholdRows => $_getIZ(1);
  @$pb.TagNumber(20)
  set envelopeFlushThresholdRows($core.int value) =>
      $_setUnsignedInt32(1, value);
  @$pb.TagNumber(20)
  $core.bool hasEnvelopeFlushThresholdRows() => $_has(1);
  @$pb.TagNumber(20)
  void clearEnvelopeFlushThresholdRows() => $_clearField(20);
}

class SetEnvelopeFlushResponse extends $pb.GeneratedMessage {
  factory SetEnvelopeFlushResponse({
    XtcpConfig? config,
  }) {
    final result = SetEnvelopeFlushResponse._();
    if (config != null) result.config = config;
    return result;
  }

  SetEnvelopeFlushResponse._();

  factory SetEnvelopeFlushResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetEnvelopeFlushResponse()..mergeFromBuffer(data, registry);
  factory SetEnvelopeFlushResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      SetEnvelopeFlushResponse()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SetEnvelopeFlushResponse',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: SetEnvelopeFlushResponse.$_createMessage)
    ..aOM<XtcpConfig>(1, _omitFieldNames ? '' : 'config',
        subBuilder: XtcpConfig.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetEnvelopeFlushResponse clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SetEnvelopeFlushResponse copyWith(
          void Function(SetEnvelopeFlushResponse) updates) =>
      super.copyWith((message) => updates(message as SetEnvelopeFlushResponse))
          as SetEnvelopeFlushResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use SetEnvelopeFlushResponse() / SetEnvelopeFlushResponse.new instead')
  static SetEnvelopeFlushResponse create() => SetEnvelopeFlushResponse._();
  static $pb.GeneratedMessage $_createMessage() => SetEnvelopeFlushResponse._();
  @$core.override
  SetEnvelopeFlushResponse createEmptyInstance() =>
      SetEnvelopeFlushResponse._();
  @$core.pragma('dart2js:noInline')
  static SetEnvelopeFlushResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SetEnvelopeFlushResponse>(
          SetEnvelopeFlushResponse.$_createMessage);
  static SetEnvelopeFlushResponse? _defaultInstance;

  @$pb.TagNumber(1)
  XtcpConfig get config => $_getN(0);
  @$pb.TagNumber(1)
  set config(XtcpConfig value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasConfig() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfig() => $_clearField(1);
  @$pb.TagNumber(1)
  XtcpConfig ensureConfig() => $_ensure(0);
}

class ListenerEndpoint extends $pb.GeneratedMessage {
  factory ListenerEndpoint({
    ListenerNetwork? network,
    $core.String? address,
    $core.int? unixSocketMode,
    $core.bool? unlinkStaleUnixSocket,
    $core.int? maxConnections,
    $core.int? acceptRatePerSecond,
    $core.int? acceptBurst,
  }) {
    final result = ListenerEndpoint._();
    if (network != null) result.network = network;
    if (address != null) result.address = address;
    if (unixSocketMode != null) result.unixSocketMode = unixSocketMode;
    if (unlinkStaleUnixSocket != null)
      result.unlinkStaleUnixSocket = unlinkStaleUnixSocket;
    if (maxConnections != null) result.maxConnections = maxConnections;
    if (acceptRatePerSecond != null)
      result.acceptRatePerSecond = acceptRatePerSecond;
    if (acceptBurst != null) result.acceptBurst = acceptBurst;
    return result;
  }

  ListenerEndpoint._();

  factory ListenerEndpoint.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListenerEndpoint()..mergeFromBuffer(data, registry);
  factory ListenerEndpoint.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListenerEndpoint()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListenerEndpoint',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: ListenerEndpoint.$_createMessage)
    ..aE<ListenerNetwork>(1, _omitFieldNames ? '' : 'network',
        enumValues: ListenerNetwork.values)
    ..aOS(2, _omitFieldNames ? '' : 'address')
    ..aI(3, _omitFieldNames ? '' : 'unixSocketMode',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(4, _omitFieldNames ? '' : 'unlinkStaleUnixSocket')
    ..aI(5, _omitFieldNames ? '' : 'maxConnections',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(6, _omitFieldNames ? '' : 'acceptRatePerSecond',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(7, _omitFieldNames ? '' : 'acceptBurst',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListenerEndpoint clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListenerEndpoint copyWith(void Function(ListenerEndpoint) updates) =>
      super.copyWith((message) => updates(message as ListenerEndpoint))
          as ListenerEndpoint;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ListenerEndpoint() / ListenerEndpoint.new instead')
  static ListenerEndpoint create() => ListenerEndpoint._();
  static $pb.GeneratedMessage $_createMessage() => ListenerEndpoint._();
  @$core.override
  ListenerEndpoint createEmptyInstance() => ListenerEndpoint._();
  @$core.pragma('dart2js:noInline')
  static ListenerEndpoint getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ListenerEndpoint>(
          ListenerEndpoint.$_createMessage);
  static ListenerEndpoint? _defaultInstance;

  @$pb.TagNumber(1)
  ListenerNetwork get network => $_getN(0);
  @$pb.TagNumber(1)
  set network(ListenerNetwork value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasNetwork() => $_has(0);
  @$pb.TagNumber(1)
  void clearNetwork() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get address => $_getSZ(1);
  @$pb.TagNumber(2)
  set address($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasAddress() => $_has(1);
  @$pb.TagNumber(2)
  void clearAddress() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get unixSocketMode => $_getIZ(2);
  @$pb.TagNumber(3)
  set unixSocketMode($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasUnixSocketMode() => $_has(2);
  @$pb.TagNumber(3)
  void clearUnixSocketMode() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get unlinkStaleUnixSocket => $_getBF(3);
  @$pb.TagNumber(4)
  set unlinkStaleUnixSocket($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasUnlinkStaleUnixSocket() => $_has(3);
  @$pb.TagNumber(4)
  void clearUnlinkStaleUnixSocket() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get maxConnections => $_getIZ(4);
  @$pb.TagNumber(5)
  set maxConnections($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasMaxConnections() => $_has(4);
  @$pb.TagNumber(5)
  void clearMaxConnections() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get acceptRatePerSecond => $_getIZ(5);
  @$pb.TagNumber(6)
  set acceptRatePerSecond($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(6)
  $core.bool hasAcceptRatePerSecond() => $_has(5);
  @$pb.TagNumber(6)
  void clearAcceptRatePerSecond() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get acceptBurst => $_getIZ(6);
  @$pb.TagNumber(7)
  set acceptBurst($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasAcceptBurst() => $_has(6);
  @$pb.TagNumber(7)
  void clearAcceptBurst() => $_clearField(7);
}

class ListenerAuth extends $pb.GeneratedMessage {
  factory ListenerAuth({
    ListenerAuthMode? mode,
    $core.String? rawToken,
    $core.String? hmacSharedKey,
    $core.int? signedTokenSkewMinutes,
    $1.Duration? failureJitterMin,
    $1.Duration? failureJitterMax,
    $core.String? rawTokenFile,
    $core.String? hmacSharedKeyFile,
  }) {
    final result = ListenerAuth._();
    if (mode != null) result.mode = mode;
    if (rawToken != null) result.rawToken = rawToken;
    if (hmacSharedKey != null) result.hmacSharedKey = hmacSharedKey;
    if (signedTokenSkewMinutes != null)
      result.signedTokenSkewMinutes = signedTokenSkewMinutes;
    if (failureJitterMin != null) result.failureJitterMin = failureJitterMin;
    if (failureJitterMax != null) result.failureJitterMax = failureJitterMax;
    if (rawTokenFile != null) result.rawTokenFile = rawTokenFile;
    if (hmacSharedKeyFile != null) result.hmacSharedKeyFile = hmacSharedKeyFile;
    return result;
  }

  ListenerAuth._();

  factory ListenerAuth.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListenerAuth()..mergeFromBuffer(data, registry);
  factory ListenerAuth.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      ListenerAuth()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListenerAuth',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: ListenerAuth.$_createMessage)
    ..aE<ListenerAuthMode>(1, _omitFieldNames ? '' : 'mode',
        enumValues: ListenerAuthMode.values)
    ..aOS(2, _omitFieldNames ? '' : 'rawToken')
    ..aOS(3, _omitFieldNames ? '' : 'hmacSharedKey')
    ..aI(4, _omitFieldNames ? '' : 'signedTokenSkewMinutes',
        fieldType: $pb.PbFieldType.OU3)
    ..aOM<$1.Duration>(5, _omitFieldNames ? '' : 'failureJitterMin',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(6, _omitFieldNames ? '' : 'failureJitterMax',
        subBuilder: $1.Duration.$_createMessage)
    ..aOS(7, _omitFieldNames ? '' : 'rawTokenFile')
    ..aOS(8, _omitFieldNames ? '' : 'hmacSharedKeyFile')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListenerAuth clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListenerAuth copyWith(void Function(ListenerAuth) updates) =>
      super.copyWith((message) => updates(message as ListenerAuth))
          as ListenerAuth;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use ListenerAuth() / ListenerAuth.new instead')
  static ListenerAuth create() => ListenerAuth._();
  static $pb.GeneratedMessage $_createMessage() => ListenerAuth._();
  @$core.override
  ListenerAuth createEmptyInstance() => ListenerAuth._();
  @$core.pragma('dart2js:noInline')
  static ListenerAuth getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<ListenerAuth>(
          ListenerAuth.$_createMessage);
  static ListenerAuth? _defaultInstance;

  @$pb.TagNumber(1)
  ListenerAuthMode get mode => $_getN(0);
  @$pb.TagNumber(1)
  set mode(ListenerAuthMode value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasMode() => $_has(0);
  @$pb.TagNumber(1)
  void clearMode() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get rawToken => $_getSZ(1);
  @$pb.TagNumber(2)
  set rawToken($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasRawToken() => $_has(1);
  @$pb.TagNumber(2)
  void clearRawToken() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get hmacSharedKey => $_getSZ(2);
  @$pb.TagNumber(3)
  set hmacSharedKey($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasHmacSharedKey() => $_has(2);
  @$pb.TagNumber(3)
  void clearHmacSharedKey() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get signedTokenSkewMinutes => $_getIZ(3);
  @$pb.TagNumber(4)
  set signedTokenSkewMinutes($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasSignedTokenSkewMinutes() => $_has(3);
  @$pb.TagNumber(4)
  void clearSignedTokenSkewMinutes() => $_clearField(4);

  @$pb.TagNumber(5)
  $1.Duration get failureJitterMin => $_getN(4);
  @$pb.TagNumber(5)
  set failureJitterMin($1.Duration value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasFailureJitterMin() => $_has(4);
  @$pb.TagNumber(5)
  void clearFailureJitterMin() => $_clearField(5);
  @$pb.TagNumber(5)
  $1.Duration ensureFailureJitterMin() => $_ensure(4);

  @$pb.TagNumber(6)
  $1.Duration get failureJitterMax => $_getN(5);
  @$pb.TagNumber(6)
  set failureJitterMax($1.Duration value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasFailureJitterMax() => $_has(5);
  @$pb.TagNumber(6)
  void clearFailureJitterMax() => $_clearField(6);
  @$pb.TagNumber(6)
  $1.Duration ensureFailureJitterMax() => $_ensure(5);

  /// Path to a file holding raw_token, read when the listener starts. For a
  /// per-listener credential (Listener.auth / admin_auth), so the config
  /// carries a path rather than the secret. The file must be a regular file
  /// with no group or other permission bits.
  @$pb.TagNumber(7)
  $core.String get rawTokenFile => $_getSZ(6);
  @$pb.TagNumber(7)
  set rawTokenFile($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasRawTokenFile() => $_has(6);
  @$pb.TagNumber(7)
  void clearRawTokenFile() => $_clearField(7);

  /// Path to a file holding hmac_shared_key; as raw_token_file.
  @$pb.TagNumber(8)
  $core.String get hmacSharedKeyFile => $_getSZ(7);
  @$pb.TagNumber(8)
  set hmacSharedKeyFile($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasHmacSharedKeyFile() => $_has(7);
  @$pb.TagNumber(8)
  void clearHmacSharedKeyFile() => $_clearField(8);
}

/// A listener: one socket, one credential pair, and the endpoint classes it
/// serves. See docs/security.md#listeners for the rules checked at startup.
class Listener extends $pb.GeneratedMessage {
  factory Listener({
    $core.String? name,
    ListenerEndpoint? endpoint,
    ListenerAuth? auth,
    ListenerAuth? adminAuth,
    $core.Iterable<EndpointClass>? serves,
  }) {
    final result = Listener._();
    if (name != null) result.name = name;
    if (endpoint != null) result.endpoint = endpoint;
    if (auth != null) result.auth = auth;
    if (adminAuth != null) result.adminAuth = adminAuth;
    if (serves != null) result.serves.addAll(serves);
    return result;
  }

  Listener._();

  factory Listener.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Listener()..mergeFromBuffer(data, registry);
  factory Listener.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Listener()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Listener',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: Listener.$_createMessage)
    ..aOS(1, _omitFieldNames ? '' : 'name')
    ..aOM<ListenerEndpoint>(2, _omitFieldNames ? '' : 'endpoint',
        subBuilder: ListenerEndpoint.$_createMessage)
    ..aOM<ListenerAuth>(3, _omitFieldNames ? '' : 'auth',
        subBuilder: ListenerAuth.$_createMessage)
    ..aOM<ListenerAuth>(4, _omitFieldNames ? '' : 'adminAuth',
        subBuilder: ListenerAuth.$_createMessage)
    ..pc<EndpointClass>(5, _omitFieldNames ? '' : 'serves', $pb.PbFieldType.KE,
        valueOf: EndpointClass.valueOf,
        enumValues: EndpointClass.values,
        defaultEnumValue: EndpointClass.ENDPOINT_CLASS_UNSPECIFIED)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Listener clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Listener copyWith(void Function(Listener) updates) =>
      super.copyWith((message) => updates(message as Listener)) as Listener;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Listener() / Listener.new instead')
  static Listener create() => Listener._();
  static $pb.GeneratedMessage $_createMessage() => Listener._();
  @$core.override
  Listener createEmptyInstance() => Listener._();
  @$core.pragma('dart2js:noInline')
  static Listener getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Listener>(Listener.$_createMessage);
  static Listener? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get name => $_getSZ(0);
  @$pb.TagNumber(1)
  set name($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasName() => $_has(0);
  @$pb.TagNumber(1)
  void clearName() => $_clearField(1);

  /// network unix, or tcp typed explicitly. An unset network with an
  /// address that is an absolute path means unix.
  @$pb.TagNumber(2)
  ListenerEndpoint get endpoint => $_getN(1);
  @$pb.TagNumber(2)
  set endpoint(ListenerEndpoint value) => $_setField(2, value);
  @$pb.TagNumber(2)
  $core.bool hasEndpoint() => $_has(1);
  @$pb.TagNumber(2)
  void clearEndpoint() => $_clearField(2);
  @$pb.TagNumber(2)
  ListenerEndpoint ensureEndpoint() => $_ensure(1);

  /// Unset: the daemon-wide listener_auth (-listenerAuthMode and the
  /// LISTENER_* variables). An unspecified mode means raw.
  @$pb.TagNumber(3)
  ListenerAuth get auth => $_getN(2);
  @$pb.TagNumber(3)
  set auth(ListenerAuth value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasAuth() => $_has(2);
  @$pb.TagNumber(3)
  void clearAuth() => $_clearField(3);
  @$pb.TagNumber(3)
  ListenerAuth ensureAuth() => $_ensure(2);

  /// Unset: the daemon-wide admin_listener_auth.
  @$pb.TagNumber(4)
  ListenerAuth get adminAuth => $_getN(3);
  @$pb.TagNumber(4)
  set adminAuth(ListenerAuth value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasAdminAuth() => $_has(3);
  @$pb.TagNumber(4)
  void clearAdminAuth() => $_clearField(4);
  @$pb.TagNumber(4)
  ListenerAuth ensureAdminAuth() => $_ensure(3);

  @$pb.TagNumber(5)
  $pb.PbList<EndpointClass> get serves => $_getList(4);
}

/// Embedded physical link monitor (pkg/linkmonitor), the same one the
/// standalone go-link-monitor runs. Unset durations and empty strings take the
/// library defaults (see linkmonitor.DefaultConfig); xtcp2 supplies its own
/// baseline_file default. An embedded and a standalone monitor must not share a
/// baseline file: the second fails to take the lock and xtcp2 exits.
class LinkMonitorConfig extends $pb.GeneratedMessage {
  factory LinkMonitorConfig({
    $core.bool? enable,
    $core.String? baselineFile,
    $1.Duration? settle,
    $1.Duration? resync,
    $1.Duration? statsInterval,
    $core.String? statsInclude,
    $core.String? statsExclude,
    $core.String? netstatFields,
    $core.Iterable<$core.String>? maxSpeedExceptions,
    $core.String? metricsCoreInclude,
    $core.String? metricsCoreExclude,
    $core.bool? metricsAll,
    $core.String? collectionMode,
    $1.Duration? watchInterval,
    $1.Duration? slowInterval,
    $1.Duration? onDemandTtl,
    $1.Duration? onDemandWait,
    $1.Duration? errorWindow,
    $1.Duration? flapWindow,
    $core.String? errorClasses,
    $core.String? errorExclude,
    $core.String? metricsCategories,
    $core.bool? metricsInterfacePaths,
    $core.String? metricsAllPath,
    $core.bool? ipPaths,
    $core.int? ipMaxBytes,
    $core.String? ipListen,
    $1.Duration? learnDeadline,
  }) {
    final result = LinkMonitorConfig._();
    if (enable != null) result.enable = enable;
    if (baselineFile != null) result.baselineFile = baselineFile;
    if (settle != null) result.settle = settle;
    if (resync != null) result.resync = resync;
    if (statsInterval != null) result.statsInterval = statsInterval;
    if (statsInclude != null) result.statsInclude = statsInclude;
    if (statsExclude != null) result.statsExclude = statsExclude;
    if (netstatFields != null) result.netstatFields = netstatFields;
    if (maxSpeedExceptions != null)
      result.maxSpeedExceptions.addAll(maxSpeedExceptions);
    if (metricsCoreInclude != null)
      result.metricsCoreInclude = metricsCoreInclude;
    if (metricsCoreExclude != null)
      result.metricsCoreExclude = metricsCoreExclude;
    if (metricsAll != null) result.metricsAll = metricsAll;
    if (collectionMode != null) result.collectionMode = collectionMode;
    if (watchInterval != null) result.watchInterval = watchInterval;
    if (slowInterval != null) result.slowInterval = slowInterval;
    if (onDemandTtl != null) result.onDemandTtl = onDemandTtl;
    if (onDemandWait != null) result.onDemandWait = onDemandWait;
    if (errorWindow != null) result.errorWindow = errorWindow;
    if (flapWindow != null) result.flapWindow = flapWindow;
    if (errorClasses != null) result.errorClasses = errorClasses;
    if (errorExclude != null) result.errorExclude = errorExclude;
    if (metricsCategories != null) result.metricsCategories = metricsCategories;
    if (metricsInterfacePaths != null)
      result.metricsInterfacePaths = metricsInterfacePaths;
    if (metricsAllPath != null) result.metricsAllPath = metricsAllPath;
    if (ipPaths != null) result.ipPaths = ipPaths;
    if (ipMaxBytes != null) result.ipMaxBytes = ipMaxBytes;
    if (ipListen != null) result.ipListen = ipListen;
    if (learnDeadline != null) result.learnDeadline = learnDeadline;
    return result;
  }

  LinkMonitorConfig._();

  factory LinkMonitorConfig.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LinkMonitorConfig()..mergeFromBuffer(data, registry);
  factory LinkMonitorConfig.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LinkMonitorConfig()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LinkMonitorConfig',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: LinkMonitorConfig.$_createMessage)
    ..aOB(1, _omitFieldNames ? '' : 'enable')
    ..aOS(2, _omitFieldNames ? '' : 'baselineFile')
    ..aOM<$1.Duration>(3, _omitFieldNames ? '' : 'settle',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(4, _omitFieldNames ? '' : 'resync',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(5, _omitFieldNames ? '' : 'statsInterval',
        subBuilder: $1.Duration.$_createMessage)
    ..aOS(6, _omitFieldNames ? '' : 'statsInclude')
    ..aOS(7, _omitFieldNames ? '' : 'statsExclude')
    ..aOS(8, _omitFieldNames ? '' : 'netstatFields')
    ..pPS(9, _omitFieldNames ? '' : 'maxSpeedExceptions')
    ..aOS(10, _omitFieldNames ? '' : 'metricsCoreInclude')
    ..aOS(11, _omitFieldNames ? '' : 'metricsCoreExclude')
    ..aOB(12, _omitFieldNames ? '' : 'metricsAll')
    ..aOS(13, _omitFieldNames ? '' : 'collectionMode')
    ..aOM<$1.Duration>(14, _omitFieldNames ? '' : 'watchInterval',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(15, _omitFieldNames ? '' : 'slowInterval',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(16, _omitFieldNames ? '' : 'onDemandTtl',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(17, _omitFieldNames ? '' : 'onDemandWait',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(18, _omitFieldNames ? '' : 'errorWindow',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(19, _omitFieldNames ? '' : 'flapWindow',
        subBuilder: $1.Duration.$_createMessage)
    ..aOS(20, _omitFieldNames ? '' : 'errorClasses')
    ..aOS(21, _omitFieldNames ? '' : 'errorExclude')
    ..aOS(22, _omitFieldNames ? '' : 'metricsCategories')
    ..aOB(23, _omitFieldNames ? '' : 'metricsInterfacePaths')
    ..aOS(24, _omitFieldNames ? '' : 'metricsAllPath')
    ..aOB(25, _omitFieldNames ? '' : 'ipPaths')
    ..aI(26, _omitFieldNames ? '' : 'ipMaxBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(27, _omitFieldNames ? '' : 'ipListen')
    ..aOM<$1.Duration>(28, _omitFieldNames ? '' : 'learnDeadline',
        subBuilder: $1.Duration.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LinkMonitorConfig clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LinkMonitorConfig copyWith(void Function(LinkMonitorConfig) updates) =>
      super.copyWith((message) => updates(message as LinkMonitorConfig))
          as LinkMonitorConfig;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use LinkMonitorConfig() / LinkMonitorConfig.new instead')
  static LinkMonitorConfig create() => LinkMonitorConfig._();
  static $pb.GeneratedMessage $_createMessage() => LinkMonitorConfig._();
  @$core.override
  LinkMonitorConfig createEmptyInstance() => LinkMonitorConfig._();
  @$core.pragma('dart2js:noInline')
  static LinkMonitorConfig getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<LinkMonitorConfig>(
          LinkMonitorConfig.$_createMessage);
  static LinkMonitorConfig? _defaultInstance;

  /// Start the monitor, serve LinkMonitorService and register its metrics.
  /// When false the service still answers, with FAILED_PRECONDITION.
  @$pb.TagNumber(1)
  $core.bool get enable => $_getBF(0);
  @$pb.TagNumber(1)
  set enable($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEnable() => $_has(0);
  @$pb.TagNumber(1)
  void clearEnable() => $_clearField(1);

  /// Persistent link-count baseline and state file.
  @$pb.TagNumber(2)
  $core.String get baselineFile => $_getSZ(1);
  @$pb.TagNumber(2)
  set baselineFile($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasBaselineFile() => $_has(1);
  @$pb.TagNumber(2)
  void clearBaselineFile() => $_clearField(2);

  /// Initial stable interval before the first baseline. Default 30s.
  @$pb.TagNumber(3)
  $1.Duration get settle => $_getN(2);
  @$pb.TagNumber(3)
  set settle($1.Duration value) => $_setField(3, value);
  @$pb.TagNumber(3)
  $core.bool hasSettle() => $_has(2);
  @$pb.TagNumber(3)
  void clearSettle() => $_clearField(3);
  @$pb.TagNumber(3)
  $1.Duration ensureSettle() => $_ensure(2);

  /// Full reconciliation interval. Default 1h.
  @$pb.TagNumber(4)
  $1.Duration get resync => $_getN(3);
  @$pb.TagNumber(4)
  set resync($1.Duration value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasResync() => $_has(3);
  @$pb.TagNumber(4)
  void clearResync() => $_clearField(4);
  @$pb.TagNumber(4)
  $1.Duration ensureResync() => $_ensure(3);

  /// Statistics and settings collection interval. Default 15s.
  @$pb.TagNumber(5)
  $1.Duration get statsInterval => $_getN(4);
  @$pb.TagNumber(5)
  set statsInterval($1.Duration value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasStatsInterval() => $_has(4);
  @$pb.TagNumber(5)
  void clearStatsInterval() => $_clearField(5);
  @$pb.TagNumber(5)
  $1.Duration ensureStatsInterval() => $_ensure(4);

  /// Driver/PHY statistic names to include and exclude (Go regexps).
  /// Defaults ".*" and "^$".
  @$pb.TagNumber(6)
  $core.String get statsInclude => $_getSZ(5);
  @$pb.TagNumber(6)
  set statsInclude($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasStatsInclude() => $_has(5);
  @$pb.TagNumber(6)
  void clearStatsInclude() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get statsExclude => $_getSZ(6);
  @$pb.TagNumber(7)
  set statsExclude($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasStatsExclude() => $_has(6);
  @$pb.TagNumber(7)
  void clearStatsExclude() => $_clearField(7);

  /// Host protocol fields (Go regexp on protocol_field). Default ".*".
  @$pb.TagNumber(8)
  $core.String get netstatFields => $_getSZ(7);
  @$pb.TagNumber(8)
  set netstatFields($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasNetstatFields() => $_has(7);
  @$pb.TagNumber(8)
  void clearNetstatFields() => $_clearField(8);

  /// Exact interface or RDMA port selectors allowed below maximum speed, each
  /// optionally NAME=SPEED to allow only that speed (e.g. eno1=1G).
  @$pb.TagNumber(9)
  $pb.PbList<$core.String> get maxSpeedExceptions => $_getList(8);

  /// Anchored regexps selecting the metric names xtcp2 serves. When both are
  /// empty xtcp2 serves the alerting summary; otherwise an empty include is
  /// the core audit set and an empty exclude removes nothing. Ignored when
  /// metrics_all is set.
  @$pb.TagNumber(10)
  $core.String get metricsCoreInclude => $_getSZ(9);
  @$pb.TagNumber(10)
  set metricsCoreInclude($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasMetricsCoreInclude() => $_has(9);
  @$pb.TagNumber(10)
  void clearMetricsCoreInclude() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.String get metricsCoreExclude => $_getSZ(10);
  @$pb.TagNumber(11)
  set metricsCoreExclude($core.String value) => $_setString(10, value);
  @$pb.TagNumber(11)
  $core.bool hasMetricsCoreExclude() => $_has(10);
  @$pb.TagNumber(11)
  void clearMetricsCoreExclude() => $_clearField(11);

  /// Register every link-monitor metric instead of the summary. The full set
  /// is thousands of series on a large host.
  @$pb.TagNumber(12)
  $core.bool get metricsAll => $_getBF(11);
  @$pb.TagNumber(12)
  set metricsAll($core.bool value) => $_setBool(11, value);
  @$pb.TagNumber(12)
  $core.bool hasMetricsAll() => $_has(11);
  @$pb.TagNumber(12)
  void clearMetricsAll() => $_clearField(12);

  /// Collection mode: "poll" (the default when empty) collects every
  /// collector each stats_interval; "on-demand" polls the error and state
  /// collectors each watch_interval and the link settings each
  /// slow_interval, and collects the rest when xtcp2 serves them, reusing
  /// data younger than on_demand_ttl.
  @$pb.TagNumber(13)
  $core.String get collectionMode => $_getSZ(12);
  @$pb.TagNumber(13)
  set collectionMode($core.String value) => $_setString(12, value);
  @$pb.TagNumber(13)
  $core.bool hasCollectionMode() => $_has(12);
  @$pb.TagNumber(13)
  void clearCollectionMode() => $_clearField(13);

  /// On demand: error and state polling interval. Default 60s.
  @$pb.TagNumber(14)
  $1.Duration get watchInterval => $_getN(13);
  @$pb.TagNumber(14)
  set watchInterval($1.Duration value) => $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasWatchInterval() => $_has(13);
  @$pb.TagNumber(14)
  void clearWatchInterval() => $_clearField(14);
  @$pb.TagNumber(14)
  $1.Duration ensureWatchInterval() => $_ensure(13);

  /// On demand: settings and RDMA capability polling interval. Default 300s.
  @$pb.TagNumber(15)
  $1.Duration get slowInterval => $_getN(14);
  @$pb.TagNumber(15)
  set slowInterval($1.Duration value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasSlowInterval() => $_has(14);
  @$pb.TagNumber(15)
  void clearSlowInterval() => $_clearField(15);
  @$pb.TagNumber(15)
  $1.Duration ensureSlowInterval() => $_ensure(14);

  /// On demand: how long collected detail is reused. Default 15s; 0
  /// collects on every scrape.
  @$pb.TagNumber(16)
  $1.Duration get onDemandTtl => $_getN(15);
  @$pb.TagNumber(16)
  set onDemandTtl($1.Duration value) => $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasOnDemandTtl() => $_has(15);
  @$pb.TagNumber(16)
  void clearOnDemandTtl() => $_clearField(16);
  @$pb.TagNumber(16)
  $1.Duration ensureOnDemandTtl() => $_ensure(15);

  /// On demand: longest a detail scrape waits for collection before serving
  /// what it has. Default 5s; under the 10s detail path timeout.
  @$pb.TagNumber(17)
  $1.Duration get onDemandWait => $_getN(16);
  @$pb.TagNumber(17)
  set onDemandWait($1.Duration value) => $_setField(17, value);
  @$pb.TagNumber(17)
  $core.bool hasOnDemandWait() => $_has(16);
  @$pb.TagNumber(17)
  void clearOnDemandWait() => $_clearField(17);
  @$pb.TagNumber(17)
  $1.Duration ensureOnDemandWait() => $_ensure(16);

  /// How long an error counter increase, and a link flap, stays a problem.
  /// Default 180s; 0 disables. A nonzero window is at least the poll
  /// interval of the collector it watches.
  @$pb.TagNumber(18)
  $1.Duration get errorWindow => $_getN(17);
  @$pb.TagNumber(18)
  set errorWindow($1.Duration value) => $_setField(18, value);
  @$pb.TagNumber(18)
  $core.bool hasErrorWindow() => $_has(17);
  @$pb.TagNumber(18)
  void clearErrorWindow() => $_clearField(18);
  @$pb.TagNumber(18)
  $1.Duration ensureErrorWindow() => $_ensure(17);

  @$pb.TagNumber(19)
  $1.Duration get flapWindow => $_getN(18);
  @$pb.TagNumber(19)
  set flapWindow($1.Duration value) => $_setField(19, value);
  @$pb.TagNumber(19)
  $core.bool hasFlapWindow() => $_has(18);
  @$pb.TagNumber(19)
  void clearFlapWindow() => $_clearField(19);
  @$pb.TagNumber(19)
  $1.Duration ensureFlapWindow() => $_ensure(18);

  /// Comma-separated error classes that count as problems: link, rdma, drop.
  /// Unset is "link,rdma"; empty counts none.
  @$pb.TagNumber(20)
  $core.String get errorClasses => $_getSZ(19);
  @$pb.TagNumber(20)
  set errorClasses($core.String value) => $_setString(19, value);
  @$pb.TagNumber(20)
  $core.bool hasErrorClasses() => $_has(19);
  @$pb.TagNumber(20)
  void clearErrorClasses() => $_clearField(20);

  /// Anchored regexp of error series keys never counted as problems.
  @$pb.TagNumber(21)
  $core.String get errorExclude => $_getSZ(20);
  @$pb.TagNumber(21)
  set errorExclude($core.String value) => $_setString(20, value);
  @$pb.TagNumber(21)
  $core.bool hasErrorExclude() => $_has(20);
  @$pb.TagNumber(21)
  void clearErrorExclude() => $_clearField(21);

  /// Comma-separated detail categories served at <promPath>/<category>:
  /// link, traffic, ethtool, driver, rdma, netstat, collection. Unset is
  /// every category; empty serves none.
  @$pb.TagNumber(22)
  $core.String get metricsCategories => $_getSZ(21);
  @$pb.TagNumber(22)
  set metricsCategories($core.String value) => $_setString(21, value);
  @$pb.TagNumber(22)
  $core.bool hasMetricsCategories() => $_has(21);
  @$pb.TagNumber(22)
  void clearMetricsCategories() => $_clearField(22);

  /// Serve <promPath>/<category>/<interface> and <metrics_all_path>/<interface>.
  /// Unset is true.
  @$pb.TagNumber(23)
  $core.bool get metricsInterfacePaths => $_getBF(22);
  @$pb.TagNumber(23)
  set metricsInterfacePaths($core.bool value) => $_setBool(22, value);
  @$pb.TagNumber(23)
  $core.bool hasMetricsInterfacePaths() => $_has(22);
  @$pb.TagNumber(23)
  void clearMetricsInterfacePaths() => $_clearField(23);

  /// The all-metrics path. Unset is "/metrics-all"; empty serves none.
  @$pb.TagNumber(24)
  $core.String get metricsAllPath => $_getSZ(23);
  @$pb.TagNumber(24)
  set metricsAllPath($core.String value) => $_setString(23, value);
  @$pb.TagNumber(24)
  $core.bool hasMetricsAllPath() => $_has(23);
  @$pb.TagNumber(24)
  void clearMetricsAllPath() => $_clearField(24);

  /// Serve the read-only `ip … show` paths under /ip and /i. They expose
  /// host addresses, so they are off by default.
  @$pb.TagNumber(25)
  $core.bool get ipPaths => $_getBF(24);
  @$pb.TagNumber(25)
  set ipPaths($core.bool value) => $_setBool(24, value);
  @$pb.TagNumber(25)
  $core.bool hasIpPaths() => $_has(24);
  @$pb.TagNumber(25)
  void clearIpPaths() => $_clearField(25);

  /// Largest /ip response body in bytes. 0 is the default, 32 MiB.
  @$pb.TagNumber(26)
  $core.int get ipMaxBytes => $_getIZ(25);
  @$pb.TagNumber(26)
  set ipMaxBytes($core.int value) => $_setUnsignedInt32(25, value);
  @$pb.TagNumber(26)
  $core.bool hasIpMaxBytes() => $_has(25);
  @$pb.TagNumber(26)
  void clearIpMaxBytes() => $_clearField(26);

  /// A loopback host:port serving /ip and /i on a listener of their own,
  /// without listener auth, instead of on the Prometheus listener. Empty
  /// keeps them on the Prometheus listener. Needs ip_paths; the host must be
  /// a loopback IP literal, and connections from any other source address
  /// are closed.
  @$pb.TagNumber(27)
  $core.String get ipListen => $_getSZ(26);
  @$pb.TagNumber(27)
  set ipListen($core.String value) => $_setString(26, value);
  @$pb.TagNumber(27)
  $core.bool hasIpListen() => $_has(26);
  @$pb.TagNumber(27)
  void clearIpListen() => $_clearField(27);

  /// How long after start to wait for a learned baseline before taking the
  /// visible up count as a provisional one, kept in memory only and flagged
  /// by baseline_provisional, so up_links_delta still reports when the count
  /// never becomes ready. Unset is 5m; 0 waits forever.
  @$pb.TagNumber(28)
  $1.Duration get learnDeadline => $_getN(27);
  @$pb.TagNumber(28)
  set learnDeadline($1.Duration value) => $_setField(28, value);
  @$pb.TagNumber(28)
  $core.bool hasLearnDeadline() => $_has(27);
  @$pb.TagNumber(28)
  void clearLearnDeadline() => $_clearField(28);
  @$pb.TagNumber(28)
  $1.Duration ensureLearnDeadline() => $_ensure(27);
}

/// xtcp configuration
///
/// Field-number layout (renumbered into subject blocks 2026-09; the binary form
/// is never persisted — it only crosses the gRPC hop between xtcp2 and
/// xtcp2ctl/xtcp2client, which are built from this repo's gen/go together, and
/// protojson/prototext map by NAME — so renumbering is safe). Add new knobs in
/// the free space of the matching block; open a new block above 269 for a new
/// subject.
///   10-39    polling & netlink (dump cadence, netlinker plumbing, io_uring)
///   40-49    namespace reconcile
///   50-59    capture / debug
///   60-79    output, destination-agnostic (dest, marshal, csv, envelope)
///   80-99    kafka destination
///   100-129  s3parquet destination
///   130-149  identity & labels stamped on every record
///   150-159  network knobs for xtcp2's own listeners
///   160-169  gRPC
///   170-179  profiling
///   200-249  best-effort enrichment (container 200s, lldp 210s, nic 220s,
///            nsid 230s, asn 240-244, locality 245-249)
///   250-269  embedded subsystems (link monitor 250)
class XtcpConfig extends $pb.GeneratedMessage {
  factory XtcpConfig({
    $fixnum.Int64? nlTimeoutMilliseconds,
    $1.Duration? pollFrequency,
    $1.Duration? pollTimeout,
    $core.int? pollJitterPct,
    $fixnum.Int64? maxLoops,
    $core.int? netlinkers,
    $core.int? netlinkersDoneChanSize,
    $core.int? nlmsgSeq,
    $fixnum.Int64? packetSize,
    $core.int? packetSizeMply,
    $fixnum.Int64? modulus,
    EnabledDeserializers? enabledDeserializers,
    $core.bool? ioUring,
    $core.int? ioUringRecvBatchSize,
    $core.int? ioUringCqeBatchSize,
    $fixnum.Int64? maxDumpBytes,
    $fixnum.Int64? maxRecordsPerNetns,
    $fixnum.Int64? maxRecordsPerPoll,
    $core.int? ioUringSockstatBatchSize,
    $core.int? ioUringSockstatWorkers,
    $core.bool? reportOwnListenerSockets,
    $1.Duration? reconcileFrequency,
    $core.bool? reconcileBeforePoll,
    $core.int? maxNetns,
    $1.Duration? reconcileTimeout,
    $core.int? maxNetnsPerOwner,
    $core.int? maxNetnsAddsPerReconcile,
    $core.String? nsDiscovery,
    $core.int? writeFiles,
    $core.String? capturePath,
    $core.int? destWriteFiles,
    $core.int? debugLevel,
    $core.bool? debugPrometheus,
    $core.String? dest,
    $core.String? marshalTo,
    $core.String? csvColumns,
    $core.String? xtcpProtoFile,
    $core.int? envelopeFlushThresholdBytes,
    $core.int? envelopeFlushThresholdRows,
    $core.String? topic,
    $core.String? kafkaSchemaUrl,
    $1.Duration? kafkaProduceTimeout,
    $core.String? kafkaCompression,
    $core.String? s3Endpoint,
    $core.String? s3Region,
    $core.String? s3Bucket,
    $core.String? s3Prefix,
    $core.String? s3AccessKey,
    $core.String? s3SecretKey,
    $core.bool? s3SkipBucketProbe,
    $core.bool? s3AllowInsecure,
    $core.String? s3CaFile,
    $core.int? s3ParquetFlushThresholdBytes,
    $1.Duration? s3FlushInterval,
    $core.int? s3FlushJitterPct,
    $core.int? s3FlushThresholdJitterPct,
    $core.int? s3UploadMaxAttempts,
    $1.Duration? s3UploadBackoffCap,
    $core.int? s3QueueDepth,
    $fixnum.Int64? s3MaxBufferedBytes,
    $core.String? s3SpillDir,
    $fixnum.Int64? s3SpillMaxBytes,
    $1.Duration? tcpWriteTimeout,
    $core.int? tcpQueueDepth,
    $fixnum.Int64? tcpMaxBufferedBytes,
    $core.String? hostname,
    $core.String? location,
    $core.String? label,
    $core.String? tag,
    $core.String? daemonVersion,
    $core.int? ipv4Ttl,
    $core.int? ipv6HopLimit,
    ListenerAuth? listenerAuth,
    ListenerEndpoint? prometheusListener,
    ListenerAuth? adminListenerAuth,
    $core.int? grpcPort,
    ListenerEndpoint? grpcListener,
    $core.Iterable<Listener>? listeners,
    $core.String? pyroscopeUrl,
    $core.String? pyroscopeAppName,
    $core.int? pyroscopeSampleHz,
    $core.int? pyroscopeUploadIntervalSec,
    $core.bool? resolveContainerId,
    $core.bool? enrichContainerEnable,
    $core.String? dockerSocketPath,
    $core.bool? enrichLldpEnable,
    $core.String? lldpdSocketPath,
    $core.String? lldpdVersionHint,
    $core.bool? enrichNicEnable,
    $core.int? uplinkCount,
    $core.Iterable<$core.String>? uplinkInterfaces,
    $core.bool? populateNsid,
    $core.bool? enrichAsnEnable,
    $core.String? asnDbPath,
    $1.Duration? asnRefreshInterval,
    $core.String? ipmetaBootstrapPath,
    $core.String? ipmetaCachePath,
    $core.bool? enrichLocalityEnable,
    $1.Duration? localityRefreshInterval,
    $core.bool? localityEventsEnable,
    LinkMonitorConfig? linkMonitor,
    $core.bool? eventsEnable,
    $core.String? eventsDest,
    $core.int? eventsFlushIntervalMs,
    $core.int? eventsFlushThresholdRows,
    $core.int? eventsFlushThresholdBytes,
  }) {
    final result = XtcpConfig._();
    if (nlTimeoutMilliseconds != null)
      result.nlTimeoutMilliseconds = nlTimeoutMilliseconds;
    if (pollFrequency != null) result.pollFrequency = pollFrequency;
    if (pollTimeout != null) result.pollTimeout = pollTimeout;
    if (pollJitterPct != null) result.pollJitterPct = pollJitterPct;
    if (maxLoops != null) result.maxLoops = maxLoops;
    if (netlinkers != null) result.netlinkers = netlinkers;
    if (netlinkersDoneChanSize != null)
      result.netlinkersDoneChanSize = netlinkersDoneChanSize;
    if (nlmsgSeq != null) result.nlmsgSeq = nlmsgSeq;
    if (packetSize != null) result.packetSize = packetSize;
    if (packetSizeMply != null) result.packetSizeMply = packetSizeMply;
    if (modulus != null) result.modulus = modulus;
    if (enabledDeserializers != null)
      result.enabledDeserializers = enabledDeserializers;
    if (ioUring != null) result.ioUring = ioUring;
    if (ioUringRecvBatchSize != null)
      result.ioUringRecvBatchSize = ioUringRecvBatchSize;
    if (ioUringCqeBatchSize != null)
      result.ioUringCqeBatchSize = ioUringCqeBatchSize;
    if (maxDumpBytes != null) result.maxDumpBytes = maxDumpBytes;
    if (maxRecordsPerNetns != null)
      result.maxRecordsPerNetns = maxRecordsPerNetns;
    if (maxRecordsPerPoll != null) result.maxRecordsPerPoll = maxRecordsPerPoll;
    if (ioUringSockstatBatchSize != null)
      result.ioUringSockstatBatchSize = ioUringSockstatBatchSize;
    if (ioUringSockstatWorkers != null)
      result.ioUringSockstatWorkers = ioUringSockstatWorkers;
    if (reportOwnListenerSockets != null)
      result.reportOwnListenerSockets = reportOwnListenerSockets;
    if (reconcileFrequency != null)
      result.reconcileFrequency = reconcileFrequency;
    if (reconcileBeforePoll != null)
      result.reconcileBeforePoll = reconcileBeforePoll;
    if (maxNetns != null) result.maxNetns = maxNetns;
    if (reconcileTimeout != null) result.reconcileTimeout = reconcileTimeout;
    if (maxNetnsPerOwner != null) result.maxNetnsPerOwner = maxNetnsPerOwner;
    if (maxNetnsAddsPerReconcile != null)
      result.maxNetnsAddsPerReconcile = maxNetnsAddsPerReconcile;
    if (nsDiscovery != null) result.nsDiscovery = nsDiscovery;
    if (writeFiles != null) result.writeFiles = writeFiles;
    if (capturePath != null) result.capturePath = capturePath;
    if (destWriteFiles != null) result.destWriteFiles = destWriteFiles;
    if (debugLevel != null) result.debugLevel = debugLevel;
    if (debugPrometheus != null) result.debugPrometheus = debugPrometheus;
    if (dest != null) result.dest = dest;
    if (marshalTo != null) result.marshalTo = marshalTo;
    if (csvColumns != null) result.csvColumns = csvColumns;
    if (xtcpProtoFile != null) result.xtcpProtoFile = xtcpProtoFile;
    if (envelopeFlushThresholdBytes != null)
      result.envelopeFlushThresholdBytes = envelopeFlushThresholdBytes;
    if (envelopeFlushThresholdRows != null)
      result.envelopeFlushThresholdRows = envelopeFlushThresholdRows;
    if (topic != null) result.topic = topic;
    if (kafkaSchemaUrl != null) result.kafkaSchemaUrl = kafkaSchemaUrl;
    if (kafkaProduceTimeout != null)
      result.kafkaProduceTimeout = kafkaProduceTimeout;
    if (kafkaCompression != null) result.kafkaCompression = kafkaCompression;
    if (s3Endpoint != null) result.s3Endpoint = s3Endpoint;
    if (s3Region != null) result.s3Region = s3Region;
    if (s3Bucket != null) result.s3Bucket = s3Bucket;
    if (s3Prefix != null) result.s3Prefix = s3Prefix;
    if (s3AccessKey != null) result.s3AccessKey = s3AccessKey;
    if (s3SecretKey != null) result.s3SecretKey = s3SecretKey;
    if (s3SkipBucketProbe != null) result.s3SkipBucketProbe = s3SkipBucketProbe;
    if (s3AllowInsecure != null) result.s3AllowInsecure = s3AllowInsecure;
    if (s3CaFile != null) result.s3CaFile = s3CaFile;
    if (s3ParquetFlushThresholdBytes != null)
      result.s3ParquetFlushThresholdBytes = s3ParquetFlushThresholdBytes;
    if (s3FlushInterval != null) result.s3FlushInterval = s3FlushInterval;
    if (s3FlushJitterPct != null) result.s3FlushJitterPct = s3FlushJitterPct;
    if (s3FlushThresholdJitterPct != null)
      result.s3FlushThresholdJitterPct = s3FlushThresholdJitterPct;
    if (s3UploadMaxAttempts != null)
      result.s3UploadMaxAttempts = s3UploadMaxAttempts;
    if (s3UploadBackoffCap != null)
      result.s3UploadBackoffCap = s3UploadBackoffCap;
    if (s3QueueDepth != null) result.s3QueueDepth = s3QueueDepth;
    if (s3MaxBufferedBytes != null)
      result.s3MaxBufferedBytes = s3MaxBufferedBytes;
    if (s3SpillDir != null) result.s3SpillDir = s3SpillDir;
    if (s3SpillMaxBytes != null) result.s3SpillMaxBytes = s3SpillMaxBytes;
    if (tcpWriteTimeout != null) result.tcpWriteTimeout = tcpWriteTimeout;
    if (tcpQueueDepth != null) result.tcpQueueDepth = tcpQueueDepth;
    if (tcpMaxBufferedBytes != null)
      result.tcpMaxBufferedBytes = tcpMaxBufferedBytes;
    if (hostname != null) result.hostname = hostname;
    if (location != null) result.location = location;
    if (label != null) result.label = label;
    if (tag != null) result.tag = tag;
    if (daemonVersion != null) result.daemonVersion = daemonVersion;
    if (ipv4Ttl != null) result.ipv4Ttl = ipv4Ttl;
    if (ipv6HopLimit != null) result.ipv6HopLimit = ipv6HopLimit;
    if (listenerAuth != null) result.listenerAuth = listenerAuth;
    if (prometheusListener != null)
      result.prometheusListener = prometheusListener;
    if (adminListenerAuth != null) result.adminListenerAuth = adminListenerAuth;
    if (grpcPort != null) result.grpcPort = grpcPort;
    if (grpcListener != null) result.grpcListener = grpcListener;
    if (listeners != null) result.listeners.addAll(listeners);
    if (pyroscopeUrl != null) result.pyroscopeUrl = pyroscopeUrl;
    if (pyroscopeAppName != null) result.pyroscopeAppName = pyroscopeAppName;
    if (pyroscopeSampleHz != null) result.pyroscopeSampleHz = pyroscopeSampleHz;
    if (pyroscopeUploadIntervalSec != null)
      result.pyroscopeUploadIntervalSec = pyroscopeUploadIntervalSec;
    if (resolveContainerId != null)
      result.resolveContainerId = resolveContainerId;
    if (enrichContainerEnable != null)
      result.enrichContainerEnable = enrichContainerEnable;
    if (dockerSocketPath != null) result.dockerSocketPath = dockerSocketPath;
    if (enrichLldpEnable != null) result.enrichLldpEnable = enrichLldpEnable;
    if (lldpdSocketPath != null) result.lldpdSocketPath = lldpdSocketPath;
    if (lldpdVersionHint != null) result.lldpdVersionHint = lldpdVersionHint;
    if (enrichNicEnable != null) result.enrichNicEnable = enrichNicEnable;
    if (uplinkCount != null) result.uplinkCount = uplinkCount;
    if (uplinkInterfaces != null)
      result.uplinkInterfaces.addAll(uplinkInterfaces);
    if (populateNsid != null) result.populateNsid = populateNsid;
    if (enrichAsnEnable != null) result.enrichAsnEnable = enrichAsnEnable;
    if (asnDbPath != null) result.asnDbPath = asnDbPath;
    if (asnRefreshInterval != null)
      result.asnRefreshInterval = asnRefreshInterval;
    if (ipmetaBootstrapPath != null)
      result.ipmetaBootstrapPath = ipmetaBootstrapPath;
    if (ipmetaCachePath != null) result.ipmetaCachePath = ipmetaCachePath;
    if (enrichLocalityEnable != null)
      result.enrichLocalityEnable = enrichLocalityEnable;
    if (localityRefreshInterval != null)
      result.localityRefreshInterval = localityRefreshInterval;
    if (localityEventsEnable != null)
      result.localityEventsEnable = localityEventsEnable;
    if (linkMonitor != null) result.linkMonitor = linkMonitor;
    if (eventsEnable != null) result.eventsEnable = eventsEnable;
    if (eventsDest != null) result.eventsDest = eventsDest;
    if (eventsFlushIntervalMs != null)
      result.eventsFlushIntervalMs = eventsFlushIntervalMs;
    if (eventsFlushThresholdRows != null)
      result.eventsFlushThresholdRows = eventsFlushThresholdRows;
    if (eventsFlushThresholdBytes != null)
      result.eventsFlushThresholdBytes = eventsFlushThresholdBytes;
    return result;
  }

  XtcpConfig._();

  factory XtcpConfig.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      XtcpConfig()..mergeFromBuffer(data, registry);
  factory XtcpConfig.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      XtcpConfig()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'XtcpConfig',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: XtcpConfig.$_createMessage)
    ..a<$fixnum.Int64>(
        10, _omitFieldNames ? '' : 'nlTimeoutMilliseconds', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$1.Duration>(11, _omitFieldNames ? '' : 'pollFrequency',
        subBuilder: $1.Duration.$_createMessage)
    ..aOM<$1.Duration>(12, _omitFieldNames ? '' : 'pollTimeout',
        subBuilder: $1.Duration.$_createMessage)
    ..aI(13, _omitFieldNames ? '' : 'pollJitterPct',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        14, _omitFieldNames ? '' : 'maxLoops', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(15, _omitFieldNames ? '' : 'netlinkers',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(16, _omitFieldNames ? '' : 'netlinkersDoneChanSize',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(17, _omitFieldNames ? '' : 'nlmsgSeq', fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        18, _omitFieldNames ? '' : 'packetSize', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(19, _omitFieldNames ? '' : 'packetSizeMply',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        20, _omitFieldNames ? '' : 'modulus', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<EnabledDeserializers>(
        21, _omitFieldNames ? '' : 'enabledDeserializers',
        subBuilder: EnabledDeserializers.$_createMessage)
    ..aOB(22, _omitFieldNames ? '' : 'ioUring')
    ..aI(23, _omitFieldNames ? '' : 'ioUringRecvBatchSize',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(24, _omitFieldNames ? '' : 'ioUringCqeBatchSize',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        25, _omitFieldNames ? '' : 'maxDumpBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        26, _omitFieldNames ? '' : 'maxRecordsPerNetns', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..a<$fixnum.Int64>(
        27, _omitFieldNames ? '' : 'maxRecordsPerPoll', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(28, _omitFieldNames ? '' : 'ioUringSockstatBatchSize',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(29, _omitFieldNames ? '' : 'ioUringSockstatWorkers',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(30, _omitFieldNames ? '' : 'reportOwnListenerSockets')
    ..aOM<$1.Duration>(40, _omitFieldNames ? '' : 'reconcileFrequency',
        subBuilder: $1.Duration.$_createMessage)
    ..aOB(41, _omitFieldNames ? '' : 'reconcileBeforePoll')
    ..aI(42, _omitFieldNames ? '' : 'maxNetns', fieldType: $pb.PbFieldType.OU3)
    ..aOM<$1.Duration>(43, _omitFieldNames ? '' : 'reconcileTimeout',
        subBuilder: $1.Duration.$_createMessage)
    ..aI(44, _omitFieldNames ? '' : 'maxNetnsPerOwner',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(45, _omitFieldNames ? '' : 'maxNetnsAddsPerReconcile',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(46, _omitFieldNames ? '' : 'nsDiscovery')
    ..aI(50, _omitFieldNames ? '' : 'writeFiles',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(51, _omitFieldNames ? '' : 'capturePath')
    ..aI(52, _omitFieldNames ? '' : 'destWriteFiles',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(53, _omitFieldNames ? '' : 'debugLevel',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(54, _omitFieldNames ? '' : 'debugPrometheus')
    ..aOS(60, _omitFieldNames ? '' : 'dest')
    ..aOS(61, _omitFieldNames ? '' : 'marshalTo')
    ..aOS(62, _omitFieldNames ? '' : 'csvColumns')
    ..aOS(63, _omitFieldNames ? '' : 'xtcpProtoFile')
    ..aI(64, _omitFieldNames ? '' : 'envelopeFlushThresholdBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(65, _omitFieldNames ? '' : 'envelopeFlushThresholdRows',
        fieldType: $pb.PbFieldType.OU3)
    ..aOS(80, _omitFieldNames ? '' : 'topic')
    ..aOS(81, _omitFieldNames ? '' : 'kafkaSchemaUrl')
    ..aOM<$1.Duration>(82, _omitFieldNames ? '' : 'kafkaProduceTimeout',
        subBuilder: $1.Duration.$_createMessage)
    ..aOS(83, _omitFieldNames ? '' : 'kafkaCompression')
    ..aOS(100, _omitFieldNames ? '' : 's3Endpoint')
    ..aOS(101, _omitFieldNames ? '' : 's3Region')
    ..aOS(102, _omitFieldNames ? '' : 's3Bucket')
    ..aOS(103, _omitFieldNames ? '' : 's3Prefix')
    ..aOS(104, _omitFieldNames ? '' : 's3AccessKey')
    ..aOS(105, _omitFieldNames ? '' : 's3SecretKey')
    ..aOB(106, _omitFieldNames ? '' : 's3SkipBucketProbe')
    ..aOB(107, _omitFieldNames ? '' : 's3AllowInsecure')
    ..aOS(108, _omitFieldNames ? '' : 's3CaFile')
    ..aI(110, _omitFieldNames ? '' : 's3ParquetFlushThresholdBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..aOM<$1.Duration>(111, _omitFieldNames ? '' : 's3FlushInterval',
        subBuilder: $1.Duration.$_createMessage)
    ..aI(112, _omitFieldNames ? '' : 's3FlushJitterPct',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(113, _omitFieldNames ? '' : 's3FlushThresholdJitterPct',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(114, _omitFieldNames ? '' : 's3UploadMaxAttempts',
        fieldType: $pb.PbFieldType.OU3)
    ..aOM<$1.Duration>(115, _omitFieldNames ? '' : 's3UploadBackoffCap',
        subBuilder: $1.Duration.$_createMessage)
    ..aI(116, _omitFieldNames ? '' : 's3QueueDepth',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        117, _omitFieldNames ? '' : 's3MaxBufferedBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(118, _omitFieldNames ? '' : 's3SpillDir')
    ..a<$fixnum.Int64>(
        119, _omitFieldNames ? '' : 's3SpillMaxBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOM<$1.Duration>(120, _omitFieldNames ? '' : 'tcpWriteTimeout',
        subBuilder: $1.Duration.$_createMessage)
    ..aI(121, _omitFieldNames ? '' : 'tcpQueueDepth',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$fixnum.Int64>(
        122, _omitFieldNames ? '' : 'tcpMaxBufferedBytes', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOS(130, _omitFieldNames ? '' : 'hostname')
    ..aOS(131, _omitFieldNames ? '' : 'location')
    ..aOS(132, _omitFieldNames ? '' : 'label')
    ..aOS(133, _omitFieldNames ? '' : 'tag')
    ..aOS(134, _omitFieldNames ? '' : 'daemonVersion')
    ..aI(150, _omitFieldNames ? '' : 'ipv4Ttl', fieldType: $pb.PbFieldType.OU3)
    ..aI(151, _omitFieldNames ? '' : 'ipv6HopLimit',
        fieldType: $pb.PbFieldType.OU3)
    ..aOM<ListenerAuth>(152, _omitFieldNames ? '' : 'listenerAuth',
        subBuilder: ListenerAuth.$_createMessage)
    ..aOM<ListenerEndpoint>(153, _omitFieldNames ? '' : 'prometheusListener',
        subBuilder: ListenerEndpoint.$_createMessage)
    ..aOM<ListenerAuth>(154, _omitFieldNames ? '' : 'adminListenerAuth',
        subBuilder: ListenerAuth.$_createMessage)
    ..aI(160, _omitFieldNames ? '' : 'grpcPort', fieldType: $pb.PbFieldType.OU3)
    ..aOM<ListenerEndpoint>(161, _omitFieldNames ? '' : 'grpcListener',
        subBuilder: ListenerEndpoint.$_createMessage)
    ..pPM<Listener>(162, _omitFieldNames ? '' : 'listeners',
        subBuilder: Listener.$_createMessage)
    ..aOS(170, _omitFieldNames ? '' : 'pyroscopeUrl')
    ..aOS(171, _omitFieldNames ? '' : 'pyroscopeAppName')
    ..aI(172, _omitFieldNames ? '' : 'pyroscopeSampleHz',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(173, _omitFieldNames ? '' : 'pyroscopeUploadIntervalSec',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(200, _omitFieldNames ? '' : 'resolveContainerId')
    ..aOB(201, _omitFieldNames ? '' : 'enrichContainerEnable')
    ..aOS(202, _omitFieldNames ? '' : 'dockerSocketPath')
    ..aOB(210, _omitFieldNames ? '' : 'enrichLldpEnable')
    ..aOS(211, _omitFieldNames ? '' : 'lldpdSocketPath')
    ..aOS(212, _omitFieldNames ? '' : 'lldpdVersionHint')
    ..aOB(220, _omitFieldNames ? '' : 'enrichNicEnable')
    ..aI(221, _omitFieldNames ? '' : 'uplinkCount',
        fieldType: $pb.PbFieldType.OU3)
    ..pPS(222, _omitFieldNames ? '' : 'uplinkInterfaces')
    ..aOB(230, _omitFieldNames ? '' : 'populateNsid')
    ..aOB(240, _omitFieldNames ? '' : 'enrichAsnEnable')
    ..aOS(241, _omitFieldNames ? '' : 'asnDbPath')
    ..aOM<$1.Duration>(242, _omitFieldNames ? '' : 'asnRefreshInterval',
        subBuilder: $1.Duration.$_createMessage)
    ..aOS(243, _omitFieldNames ? '' : 'ipmetaBootstrapPath')
    ..aOS(244, _omitFieldNames ? '' : 'ipmetaCachePath')
    ..aOB(245, _omitFieldNames ? '' : 'enrichLocalityEnable')
    ..aOM<$1.Duration>(246, _omitFieldNames ? '' : 'localityRefreshInterval',
        subBuilder: $1.Duration.$_createMessage)
    ..aOB(247, _omitFieldNames ? '' : 'localityEventsEnable')
    ..aOM<LinkMonitorConfig>(250, _omitFieldNames ? '' : 'linkMonitor',
        subBuilder: LinkMonitorConfig.$_createMessage)
    ..aOB(260, _omitFieldNames ? '' : 'eventsEnable')
    ..aOS(261, _omitFieldNames ? '' : 'eventsDest')
    ..aI(262, _omitFieldNames ? '' : 'eventsFlushIntervalMs',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(263, _omitFieldNames ? '' : 'eventsFlushThresholdRows',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(264, _omitFieldNames ? '' : 'eventsFlushThresholdBytes',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  XtcpConfig clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  XtcpConfig copyWith(void Function(XtcpConfig) updates) =>
      super.copyWith((message) => updates(message as XtcpConfig)) as XtcpConfig;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use XtcpConfig() / XtcpConfig.new instead')
  static XtcpConfig create() => XtcpConfig._();
  static $pb.GeneratedMessage $_createMessage() => XtcpConfig._();
  @$core.override
  XtcpConfig createEmptyInstance() => XtcpConfig._();
  @$core.pragma('dart2js:noInline')
  static XtcpConfig getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<XtcpConfig>(XtcpConfig.$_createMessage);
  static XtcpConfig? _defaultInstance;

  /// Netlink socket timeout in milliseconds
  /// Recommend 5000
  @$pb.TagNumber(10)
  $fixnum.Int64 get nlTimeoutMilliseconds => $_getI64(0);
  @$pb.TagNumber(10)
  set nlTimeoutMilliseconds($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(10)
  $core.bool hasNlTimeoutMilliseconds() => $_has(0);
  @$pb.TagNumber(10)
  void clearNlTimeoutMilliseconds() => $_clearField(10);

  /// Poll frequency
  /// This is how often xtcp sends the netlink dump request
  /// Recommend not too frequently, so maybe 30s or 60s
  /// The 1 s floor is the fastest cadence xtcp2 honors (the poll loop's
  /// amplification is bounded by it); it matches SetPollFrequencyRequest's
  /// and TriggerPollBurst.interval's floors.
  /// https://pkg.go.dev/google.golang.org/protobuf/types/known/durationpb
  @$pb.TagNumber(11)
  $1.Duration get pollFrequency => $_getN(1);
  @$pb.TagNumber(11)
  set pollFrequency($1.Duration value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasPollFrequency() => $_has(1);
  @$pb.TagNumber(11)
  void clearPollFrequency() => $_clearField(11);
  @$pb.TagNumber(11)
  $1.Duration ensurePollFrequency() => $_ensure(1);

  /// Poll timeout per name space
  /// Must be less than the poll frequency
  @$pb.TagNumber(12)
  $1.Duration get pollTimeout => $_getN(2);
  @$pb.TagNumber(12)
  set pollTimeout($1.Duration value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasPollTimeout() => $_has(2);
  @$pb.TagNumber(12)
  void clearPollTimeout() => $_clearField(12);
  @$pb.TagNumber(12)
  $1.Duration ensurePollTimeout() => $_ensure(2);

  /// Maximum poll-schedule jitter as a percent of poll_frequency, applied to
  /// both the startup delay before the first poll and each subsequent tick.
  /// 0 disables (immediate first poll, fixed interval). Default 20. See
  /// docs/design-jitter-and-backoff.md.
  @$pb.TagNumber(13)
  $core.int get pollJitterPct => $_getIZ(3);
  @$pb.TagNumber(13)
  set pollJitterPct($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(13)
  $core.bool hasPollJitterPct() => $_has(3);
  @$pb.TagNumber(13)
  void clearPollJitterPct() => $_clearField(13);

  /// Maximum number of loops, or zero (0) for forever
  @$pb.TagNumber(14)
  $fixnum.Int64 get maxLoops => $_getI64(4);
  @$pb.TagNumber(14)
  set maxLoops($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(14)
  $core.bool hasMaxLoops() => $_has(4);
  @$pb.TagNumber(14)
  void clearMaxLoops() => $_clearField(14);

  /// Netlinker goroutines per netlink socket ( recommend 1,2,4 range )
  /// Netlinkers read the tcp-diag response messages from the netlink socket
  /// If you have a large number of
  @$pb.TagNumber(15)
  $core.int get netlinkers => $_getIZ(5);
  @$pb.TagNumber(15)
  set netlinkers($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(15)
  $core.bool hasNetlinkers() => $_has(5);
  @$pb.TagNumber(15)
  void clearNetlinkers() => $_clearField(15);

  /// netlinkerDoneCh channel size
  /// This channel is used between the netlinkers and the poller
  /// Check the prom counter to see if the channel is too small
  /// d.pC.WithLabelValues("Deserialize", "netlinkerDoneCh", "error").Inc()
  @$pb.TagNumber(16)
  $core.int get netlinkersDoneChanSize => $_getIZ(6);
  @$pb.TagNumber(16)
  set netlinkersDoneChanSize($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(16)
  $core.bool hasNetlinkersDoneChanSize() => $_has(6);
  @$pb.TagNumber(16)
  void clearNetlinkersDoneChanSize() => $_clearField(16);

  /// nlmsg_seq sequence number (start). This gets incremented.
  @$pb.TagNumber(17)
  $core.int get nlmsgSeq => $_getIZ(7);
  @$pb.TagNumber(17)
  set nlmsgSeq($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(17)
  $core.bool hasNlmsgSeq() => $_has(7);
  @$pb.TagNumber(17)
  void clearNlmsgSeq() => $_clearField(17);

  /// netlinker packetSize.  buffer size = packetSize * packetSizeMply. Use zero (0) for syscall.Getpagesize()
  /// recommend using 0
  @$pb.TagNumber(18)
  $fixnum.Int64 get packetSize => $_getI64(8);
  @$pb.TagNumber(18)
  set packetSize($fixnum.Int64 value) => $_setInt64(8, value);
  @$pb.TagNumber(18)
  $core.bool hasPacketSize() => $_has(8);
  @$pb.TagNumber(18)
  void clearPacketSize() => $_clearField(18);

  /// netlinker packetSize multiplier.  buffer size = packetSize * packetSizeMply
  @$pb.TagNumber(19)
  $core.int get packetSizeMply => $_getIZ(9);
  @$pb.TagNumber(19)
  set packetSizeMply($core.int value) => $_setUnsignedInt32(9, value);
  @$pb.TagNumber(19)
  $core.bool hasPacketSizeMply() => $_has(9);
  @$pb.TagNumber(19)
  void clearPacketSizeMply() => $_clearField(19);

  /// modulus. Report every X socket diag messages to output
  @$pb.TagNumber(20)
  $fixnum.Int64 get modulus => $_getI64(10);
  @$pb.TagNumber(20)
  set modulus($fixnum.Int64 value) => $_setInt64(10, value);
  @$pb.TagNumber(20)
  $core.bool hasModulus() => $_has(10);
  @$pb.TagNumber(20)
  void clearModulus() => $_clearField(20);

  /// Which INET_DIAG_* extension deserializers run (keyed by short name:
  /// info, skmem, cong, tos, tc, shut, vegas, dctcp, bbr, classid, sockopt,
  /// cgroup, meminfo). Unset = daemon defaults.
  @$pb.TagNumber(21)
  EnabledDeserializers get enabledDeserializers => $_getN(11);
  @$pb.TagNumber(21)
  set enabledDeserializers(EnabledDeserializers value) => $_setField(21, value);
  @$pb.TagNumber(21)
  $core.bool hasEnabledDeserializers() => $_has(11);
  @$pb.TagNumber(21)
  void clearEnabledDeserializers() => $_clearField(21);
  @$pb.TagNumber(21)
  EnabledDeserializers ensureEnabledDeserializers() => $_ensure(11);

  /// When true, route netlink reads and raw-socket destination writes
  /// through an io_uring ring per Netlinker. Requires Linux 6.1+.
  /// Library-backed destinations (kafka, nsq, nats, valkey) ignore this
  /// flag — they continue to use their own client sockets unchanged.
  @$pb.TagNumber(22)
  $core.bool get ioUring => $_getBF(12);
  @$pb.TagNumber(22)
  set ioUring($core.bool value) => $_setBool(12, value);
  @$pb.TagNumber(22)
  $core.bool hasIoUring() => $_has(12);
  @$pb.TagNumber(22)
  void clearIoUring() => $_clearField(22);

  /// Number of receive buffers in each socket's io_uring buffer ring,
  /// rounded up to a power of two. Each holds one packet; with all in
  /// use, the multishot recv pauses until they are recycled. Ignored
  /// unless io_uring=true. Default 64.
  @$pb.TagNumber(23)
  $core.int get ioUringRecvBatchSize => $_getIZ(13);
  @$pb.TagNumber(23)
  set ioUringRecvBatchSize($core.int value) => $_setUnsignedInt32(13, value);
  @$pb.TagNumber(23)
  $core.bool hasIoUringRecvBatchSize() => $_has(13);
  @$pb.TagNumber(23)
  void clearIoUringRecvBatchSize() => $_clearField(23);

  /// Maximum CQEs reaped per PeekBatchCQE call. Larger batches amortise
  /// userland loop overhead but increase scheduling latency for the
  /// netlinker goroutine. Ignored unless io_uring=true. Default 128.
  @$pb.TagNumber(24)
  $core.int get ioUringCqeBatchSize => $_getIZ(14);
  @$pb.TagNumber(24)
  set ioUringCqeBatchSize($core.int value) => $_setUnsignedInt32(14, value);
  @$pb.TagNumber(24)
  $core.bool hasIoUringCqeBatchSize() => $_has(14);
  @$pb.TagNumber(24)
  void clearIoUringCqeBatchSize() => $_clearField(24);

  /// Cap on the bytes of one namespace's inet_diag dump per poll. Packets
  /// past it are drained from the socket without being decoded, and the
  /// dump is counted in xtcp_dump_dropped_total{reason="bytes"}, so a
  /// namespace with a huge socket table costs a metric, not the collector.
  /// Startup-only. 0 = unlimited. Daemon default 256 MiB.
  @$pb.TagNumber(25)
  $fixnum.Int64 get maxDumpBytes => $_getI64(15);
  @$pb.TagNumber(25)
  set maxDumpBytes($fixnum.Int64 value) => $_setInt64(15, value);
  @$pb.TagNumber(25)
  $core.bool hasMaxDumpBytes() => $_has(15);
  @$pb.TagNumber(25)
  void clearMaxDumpBytes() => $_clearField(25);

  /// Cap on the records one namespace contributes per poll. Records past it
  /// are dropped before attribute decode and enrichment, and the dump is
  /// counted in xtcp_dump_dropped_total{reason="records"}. Startup-only.
  /// 0 = unlimited. Daemon default 262144.
  @$pb.TagNumber(26)
  $fixnum.Int64 get maxRecordsPerNetns => $_getI64(16);
  @$pb.TagNumber(26)
  set maxRecordsPerNetns($fixnum.Int64 value) => $_setInt64(16, value);
  @$pb.TagNumber(26)
  $core.bool hasMaxRecordsPerNetns() => $_has(16);
  @$pb.TagNumber(26)
  void clearMaxRecordsPerNetns() => $_clearField(26);

  /// Budget on the records all namespaces contribute per poll. Before each
  /// poll xtcp2 reads every namespace's TCP socket count (sockstat) and,
  /// when the total is over the budget, splits it max-min fairly: a
  /// namespace over its share first stops asking for TIME_WAIT and
  /// SYN_RECV, then is sampled by port range across polls. Counted in
  /// xtcp_poll_degraded_total. Startup-only. 0 = off (sockstat is not read).
  /// Daemon default 1048576.
  @$pb.TagNumber(27)
  $fixnum.Int64 get maxRecordsPerPoll => $_getI64(17);
  @$pb.TagNumber(27)
  set maxRecordsPerPoll($fixnum.Int64 value) => $_setInt64(17, value);
  @$pb.TagNumber(27)
  $core.bool hasMaxRecordsPerPoll() => $_has(17);
  @$pb.TagNumber(27)
  void clearMaxRecordsPerPoll() => $_clearField(27);

  /// Sockstat reads queued per io_uring submit when io_uring=true.
  /// Ignored otherwise. 0 = daemon default 64; at most 1024.
  @$pb.TagNumber(28)
  $core.int get ioUringSockstatBatchSize => $_getIZ(18);
  @$pb.TagNumber(28)
  set ioUringSockstatBatchSize($core.int value) =>
      $_setUnsignedInt32(18, value);
  @$pb.TagNumber(28)
  $core.bool hasIoUringSockstatBatchSize() => $_has(18);
  @$pb.TagNumber(28)
  void clearIoUringSockstatBatchSize() => $_clearField(28);

  /// Cap on io_uring's kernel worker threads for sockstat reads (procfs
  /// reads are handed to io-wq workers). Ignored unless io_uring=true.
  /// 0 = daemon default 4; at most 64.
  @$pb.TagNumber(29)
  $core.int get ioUringSockstatWorkers => $_getIZ(19);
  @$pb.TagNumber(29)
  set ioUringSockstatWorkers($core.int value) => $_setUnsignedInt32(19, value);
  @$pb.TagNumber(29)
  $core.bool hasIoUringSockstatWorkers() => $_has(19);
  @$pb.TagNumber(29)
  void clearIoUringSockstatWorkers() => $_clearField(29);

  /// Report sockets on xtcp2's own TCP listener ports (self-observation).
  /// Default false: a record whose local OR remote port is one of the ports
  /// this daemon's own TCP listeners bound is dropped at decode — before
  /// attribute deserialization and enrichment — and counted in
  /// xtcp_counts{function="Deserialize", variable="ownListenerDrop"}.
  /// The listener's own conns are the cheapest record amplifier on the API
  /// path: an unprivileged co-tenant's ~4K idle connections to a published
  /// listener multiplied record volume ~149x (issue #342), because every
  /// attack socket is itself telemetry — both sides of each conn, in every
  /// tracked namespace. The price: a co-tenant connection to an unrelated
  /// service on the same port number is dropped too. Unix listeners produce
  /// no inet_diag records and never apply. The port set is what this daemon
  /// bound at startup; change the toggle with a restart (gRPC Set is one).
  @$pb.TagNumber(30)
  $core.bool get reportOwnListenerSockets => $_getBF(20);
  @$pb.TagNumber(30)
  set reportOwnListenerSockets($core.bool value) => $_setBool(20, value);
  @$pb.TagNumber(30)
  $core.bool hasReportOwnListenerSockets() => $_has(20);
  @$pb.TagNumber(30)
  void clearReportOwnListenerSockets() => $_clearField(30);

  /// Period of the background namespace-reconcile ticker (Method B /proc scan
  /// that converges the tracked namespace set). With reconcile_before_poll the
  /// Poller reconciles every cycle and is the real discovery mechanism, so this
  /// background pass is an occasional safety-net expected to find nothing
  /// (mapReconciler dels/stores stay 0) — the default is deliberately long (6h)
  /// so operators can confirm from the counters that it is redundant. It still
  /// matters when the poller is idle or disabled. 0 disables the background
  /// ticker entirely (the startup reconcile still runs once).
  @$pb.TagNumber(40)
  $1.Duration get reconcileFrequency => $_getN(21);
  @$pb.TagNumber(40)
  set reconcileFrequency($1.Duration value) => $_setField(40, value);
  @$pb.TagNumber(40)
  $core.bool hasReconcileFrequency() => $_has(21);
  @$pb.TagNumber(40)
  void clearReconcileFrequency() => $_clearField(40);
  @$pb.TagNumber(40)
  $1.Duration ensureReconcileFrequency() => $_ensure(21);

  /// Run a namespace reconcile immediately before each poll cycle, so a
  /// namespace that appeared since the last cycle is entered and gets a socket
  /// within ~1 poll interval instead of waiting for the background ticker. Ties
  /// discovery cadence to poll cadence; the /proc scan is zero-allocation and
  /// mutex-serialized with the background reconciler. Default true.
  @$pb.TagNumber(41)
  $core.bool get reconcileBeforePoll => $_getBF(22);
  @$pb.TagNumber(41)
  set reconcileBeforePoll($core.bool value) => $_setBool(22, value);
  @$pb.TagNumber(41)
  $core.bool hasReconcileBeforePoll() => $_has(22);
  @$pb.TagNumber(41)
  void clearReconcileBeforePoll() => $_clearField(41);

  /// Cap on the network namespaces tracked, xtcp2's own included. Each costs
  /// a netlink socket, a receiver and its decoders. At the cap, tracked
  /// namespaces keep their slots until they die; the rest wait, are counted
  /// in xtcp_netns_dropped_total each reconcile, and get freed slots in the
  /// order xtcp2 first saw them. Startup-only.
  /// 0 = unlimited. Daemon default 4096.
  @$pb.TagNumber(42)
  $core.int get maxNetns => $_getIZ(23);
  @$pb.TagNumber(42)
  set maxNetns($core.int value) => $_setUnsignedInt32(23, value);
  @$pb.TagNumber(42)
  $core.bool hasMaxNetns() => $_has(23);
  @$pb.TagNumber(42)
  void clearMaxNetns() => $_clearField(42);

  /// Time budget for one reconcile's namespace scan. A scan cut short adds
  /// what it found but deletes nothing (a partial view cannot prove a
  /// namespace is gone), and is counted in
  /// xtcp_reconcile_incomplete_total{reason="timeout"}. Bounds how long a
  /// namespace flood can delay a poll. The scan also stops after
  /// 4 x max_netns distinct namespaces (reason="scan_cap").
  /// Startup-only. 0 = no limit. Daemon default 1s.
  @$pb.TagNumber(43)
  $1.Duration get reconcileTimeout => $_getN(24);
  @$pb.TagNumber(43)
  set reconcileTimeout($1.Duration value) => $_setField(43, value);
  @$pb.TagNumber(43)
  $core.bool hasReconcileTimeout() => $_has(24);
  @$pb.TagNumber(43)
  void clearReconcileTimeout() => $_clearField(43);
  @$pb.TagNumber(43)
  $1.Duration ensureReconcileTimeout() => $_ensure(24);

  /// Cap on the namespaces one owner (the outermost container id in the
  /// namespace's cgroup) may have tracked. Bind-mounted namespaces with no
  /// live process are exempt. Candidates over it keep their queue place and
  /// are counted in xtcp_netns_dropped_total{reason="owner_quota"}.
  /// Startup-only. 0 = no limit. Daemon default 64.
  @$pb.TagNumber(44)
  $core.int get maxNetnsPerOwner => $_getIZ(25);
  @$pb.TagNumber(44)
  set maxNetnsPerOwner($core.int value) => $_setUnsignedInt32(25, value);
  @$pb.TagNumber(44)
  $core.bool hasMaxNetnsPerOwner() => $_has(25);
  @$pb.TagNumber(44)
  void clearMaxNetnsPerOwner() => $_clearField(44);

  /// Cap on namespaces added per reconcile, so a burst cannot open
  /// thousands of sockets (each a setns on a locked thread) at once. The
  /// rest wait their turn (reason="add_rate"). Startup-only.
  /// 0 = no limit. Daemon default 256.
  @$pb.TagNumber(45)
  $core.int get maxNetnsAddsPerReconcile => $_getIZ(26);
  @$pb.TagNumber(45)
  set maxNetnsAddsPerReconcile($core.int value) =>
      $_setUnsignedInt32(26, value);
  @$pb.TagNumber(45)
  $core.bool hasMaxNetnsAddsPerReconcile() => $_has(26);
  @$pb.TagNumber(45)
  void clearMaxNetnsAddsPerReconcile() => $_clearField(45);

  /// How the set of network namespaces is found. "auto" (and empty): with
  /// listns(2) where it can be trusted (Linux >= 6.19, xtcp2 in the initial
  /// user namespace, and no locality or events listener keeping a thread
  /// inside each namespace), else with the /proc scan. "listns": the same,
  /// and a warning at startup when the /proc scan is used instead. "proc":
  /// always the /proc scan. With listns the /proc scan still runs whenever
  /// an untracked namespace is listed, to find its owner and name.
  /// Startup-only. Daemon default "auto".
  @$pb.TagNumber(46)
  $core.String get nsDiscovery => $_getSZ(27);
  @$pb.TagNumber(46)
  set nsDiscovery($core.String value) => $_setString(27, value);
  @$pb.TagNumber(46)
  $core.bool hasNsDiscovery() => $_has(27);
  @$pb.TagNumber(46)
  void clearNsDiscovery() => $_clearField(46);

  /// Write netlink packets to writeFiles number of files ( to generate test data ) per netlinker
  /// xtcp will capture this many Netlink response packets when it starts
  /// This is PER netlinker
  @$pb.TagNumber(50)
  $core.int get writeFiles => $_getIZ(28);
  @$pb.TagNumber(50)
  set writeFiles($core.int value) => $_setUnsignedInt32(28, value);
  @$pb.TagNumber(50)
  $core.bool hasWriteFiles() => $_has(28);
  @$pb.TagNumber(50)
  void clearWriteFiles() => $_clearField(50);

  /// Write files path
  @$pb.TagNumber(51)
  $core.String get capturePath => $_getSZ(29);
  @$pb.TagNumber(51)
  set capturePath($core.String value) => $_setString(29, value);
  @$pb.TagNumber(51)
  $core.bool hasCapturePath() => $_has(29);
  @$pb.TagNumber(51)
  void clearCapturePath() => $_clearField(51);

  /// Write marshalled data to dest_write_files number of files ( to allow debugging of the serialization )
  /// xtcp will capture this many examples of the marshalled data
  /// This is PER poller
  @$pb.TagNumber(52)
  $core.int get destWriteFiles => $_getIZ(30);
  @$pb.TagNumber(52)
  set destWriteFiles($core.int value) => $_setUnsignedInt32(30, value);
  @$pb.TagNumber(52)
  $core.bool hasDestWriteFiles() => $_has(30);
  @$pb.TagNumber(52)
  void clearDestWriteFiles() => $_clearField(52);

  /// DebugLevel
  @$pb.TagNumber(53)
  $core.int get debugLevel => $_getIZ(31);
  @$pb.TagNumber(53)
  set debugLevel($core.int value) => $_setUnsignedInt32(31, value);
  @$pb.TagNumber(53)
  $core.bool hasDebugLevel() => $_has(31);
  @$pb.TagNumber(53)
  void clearDebugLevel() => $_clearField(53);

  /// Record the per-record Prometheus series too: Deserialize "n" and the
  /// Deserialize "nlPacketComplete" summary, each updated once per socket
  /// record. Off by default: at 100k sockets they cost more CPU than the
  /// decode itself. The per-packet and per-dump series are always on.
  /// Takes effect when the netlinkers start (a restart after a Set).
  @$pb.TagNumber(54)
  $core.bool get debugPrometheus => $_getBF(32);
  @$pb.TagNumber(54)
  set debugPrometheus($core.bool value) => $_setBool(32, value);
  @$pb.TagNumber(54)
  $core.bool hasDebugPrometheus() => $_has(32);
  @$pb.TagNumber(54)
  void clearDebugPrometheus() => $_clearField(54);

  /// kafka:127.0.0.1:9092, udp:127.0.0.1:13000, nsq:127.0.0.1:4150,
  /// nats:nats://127.0.0.1:4222, valkey:127.0.0.1:6379, null:,
  /// unix:/path/to/sock (SOCK_STREAM, length-prefixed via varint), or
  /// unixgram:/path/to/sock (SOCK_DGRAM, one record per datagram).
  /// max_len 512: a unix sun_path needs ~117 bytes (unixgram: + 108), but the
  /// http(s) destination carries a full URL — for ClickHouse/Loki/Splunk/ES
  /// and S3 endpoints the INSERT query + FORMAT + format_schema + auth query
  /// params routinely run ~150+ chars, which the old 128 cap rejected.
  @$pb.TagNumber(60)
  $core.String get dest => $_getSZ(33);
  @$pb.TagNumber(60)
  set dest($core.String value) => $_setString(33, value);
  @$pb.TagNumber(60)
  $core.bool hasDest() => $_has(33);
  @$pb.TagNumber(60)
  void clearDest() => $_clearField(60);

  /// Marshalling of the exported data (protobufList,json,prototext)
  @$pb.TagNumber(61)
  $core.String get marshalTo => $_getSZ(34);
  @$pb.TagNumber(61)
  set marshalTo($core.String value) => $_setString(34, value);
  @$pb.TagNumber(61)
  $core.bool hasMarshalTo() => $_has(34);
  @$pb.TagNumber(61)
  void clearMarshalTo() => $_clearField(61);

  /// Comma-separated subset of XtcpFlatRecord json field names selecting
  /// which columns the csv/tsv marshallers emit (e.g.
  /// "hostname,inetDiagMsgSocketSourcePort,inetDiagMsgState,tcpInfoRtt").
  /// Empty = all fields. Ignored by non-tabular marshallers.
  @$pb.TagNumber(62)
  $core.String get csvColumns => $_getSZ(35);
  @$pb.TagNumber(62)
  set csvColumns($core.String value) => $_setString(35, value);
  @$pb.TagNumber(62)
  $core.bool hasCsvColumns() => $_has(35);
  @$pb.TagNumber(62)
  void clearCsvColumns() => $_clearField(62);

  /// XtcpProtoFile — path of the xtcp_flat_record.proto the daemon reads at
  /// startup and POSTs to the Kafka schema registry (kafka_schema_url).
  @$pb.TagNumber(63)
  $core.String get xtcpProtoFile => $_getSZ(36);
  @$pb.TagNumber(63)
  set xtcpProtoFile($core.String value) => $_setString(36, value);
  @$pb.TagNumber(63)
  $core.bool hasXtcpProtoFile() => $_has(36);
  @$pb.TagNumber(63)
  void clearXtcpProtoFile() => $_clearField(63);

  /// Soft cap on the in-flight envelope's marshalled size, in bytes.
  /// Measured via proto.Size — i.e. the UNCOMPRESSED serialized size.
  /// franz-go applies ZSTD/LZ4/Snappy compression after handoff, so the
  /// actual on-wire Kafka message is typically 3-8x smaller than the
  /// proto.Size we measure here. Treat this as a conservative upper
  /// bound, not the wire size.
  ///
  /// 0 = use the daemon's compile-time default (768 KiB; see
  /// EnvelopeFlushThresholdBytesCst in pkg/xtcp/marshallers.go).
  /// Useful primarily as a safety net against records with huge
  /// `bytes` fields. For everyday batch sizing, prefer the row-count
  /// cap (envelope_flush_threshold_rows) below. Bounded at 64 MiB
  /// (#340 — no deployment can mean a bigger safety net; the same rule
  /// bounds SetEnvelopeFlushRequest so both admin paths agree).
  @$pb.TagNumber(64)
  $core.int get envelopeFlushThresholdBytes => $_getIZ(37);
  @$pb.TagNumber(64)
  set envelopeFlushThresholdBytes($core.int value) =>
      $_setUnsignedInt32(37, value);
  @$pb.TagNumber(64)
  $core.bool hasEnvelopeFlushThresholdBytes() => $_has(37);
  @$pb.TagNumber(64)
  void clearEnvelopeFlushThresholdBytes() => $_clearField(64);

  /// Soft cap on the in-flight envelope's row count. When the envelope
  /// reaches this many rows, deserialize.go triggers an early mid-poll
  /// flush. Cheaper than the byte cap (no proto.Size walk on the hot
  /// path) and more predictable for operators reasoning about batch
  /// size directly.
  ///
  /// 0 = use the daemon's compile-time default
  /// (EnvelopeFlushThresholdRowsCst, currently 10000 — chosen to align
  /// with the ClickHouse kafka_max_rows_per_message setting so a
  /// produced envelope never forces the consumer to split it). Bounded
  /// at 1,000,000 rows (#340; the same rule bounds
  /// SetEnvelopeFlushRequest so both admin paths agree).
  @$pb.TagNumber(65)
  $core.int get envelopeFlushThresholdRows => $_getIZ(38);
  @$pb.TagNumber(65)
  set envelopeFlushThresholdRows($core.int value) =>
      $_setUnsignedInt32(38, value);
  @$pb.TagNumber(65)
  $core.bool hasEnvelopeFlushThresholdRows() => $_has(38);
  @$pb.TagNumber(65)
  void clearEnvelopeFlushThresholdRows() => $_clearField(65);

  /// Kafka or NSQ topic
  @$pb.TagNumber(80)
  $core.String get topic => $_getSZ(39);
  @$pb.TagNumber(80)
  set topic($core.String value) => $_setString(39, value);
  @$pb.TagNumber(80)
  $core.bool hasTopic() => $_has(39);
  @$pb.TagNumber(80)
  void clearTopic() => $_clearField(80);

  /// Kafka schema registry url
  @$pb.TagNumber(81)
  $core.String get kafkaSchemaUrl => $_getSZ(40);
  @$pb.TagNumber(81)
  set kafkaSchemaUrl($core.String value) => $_setString(40, value);
  @$pb.TagNumber(81)
  $core.bool hasKafkaSchemaUrl() => $_has(40);
  @$pb.TagNumber(81)
  void clearKafkaSchemaUrl() => $_clearField(81);

  /// Kafka Produce context timeout.  Use 0 for no context timeout
  /// Recommend a small timeout, like 1-2 seconds
  /// kgo seems to have a bug, because the timeout is always expired
  @$pb.TagNumber(82)
  $1.Duration get kafkaProduceTimeout => $_getN(41);
  @$pb.TagNumber(82)
  set kafkaProduceTimeout($1.Duration value) => $_setField(82, value);
  @$pb.TagNumber(82)
  $core.bool hasKafkaProduceTimeout() => $_has(41);
  @$pb.TagNumber(82)
  void clearKafkaProduceTimeout() => $_clearField(82);
  @$pb.TagNumber(82)
  $1.Duration ensureKafkaProduceTimeout() => $_ensure(41);

  /// Kafka producer-batch compression codec. franz-go picks one codec
  /// from the supplied preference list that the broker advertises.
  /// Both Redpanda and ClickHouse (via librdkafka on its Kafka engine)
  /// decompress all standard codecs transparently — no consumer-side
  /// config is needed regardless of which codec is chosen here.
  ///
  /// Valid values:
  ///   "" or "auto" → preference list [zstd, lz4, snappy, none] —
  ///                  modern brokers (Redpanda, Kafka 2.1+) end up
  ///                  on zstd; older brokers fall back through the list
  ///   "zstd"       → force ZStandard (best ratio, modern default)
  ///   "lz4"        → force LZ4 (fast, low CPU)
  ///   "snappy"     → force Snappy (legacy, broad compat)
  ///   "gzip"       → force Gzip (highest CPU; legacy clients)
  ///   "none"       → no compression on the wire
  ///
  /// Pick "lz4" if xtcp2 is CPU-bound on the producer side; pick
  /// "zstd" (the default) if Kafka throughput / disk usage matters more.
  @$pb.TagNumber(83)
  $core.String get kafkaCompression => $_getSZ(42);
  @$pb.TagNumber(83)
  set kafkaCompression($core.String value) => $_setString(42, value);
  @$pb.TagNumber(83)
  $core.bool hasKafkaCompression() => $_has(42);
  @$pb.TagNumber(83)
  void clearKafkaCompression() => $_clearField(83);

  /// S3 endpoint URL, e.g. "http://127.0.0.1:9000" (MinIO) or
  /// "https://s3.amazonaws.com" (AWS). May be empty if -dest carries
  /// it via the s3parquet:<endpoint> form.
  @$pb.TagNumber(100)
  $core.String get s3Endpoint => $_getSZ(43);
  @$pb.TagNumber(100)
  set s3Endpoint($core.String value) => $_setString(43, value);
  @$pb.TagNumber(100)
  $core.bool hasS3Endpoint() => $_has(43);
  @$pb.TagNumber(100)
  void clearS3Endpoint() => $_clearField(100);

  /// S3 region. Required by some S3 implementations even when talking
  /// to a single-region MinIO. Default "us-east-1" when blank.
  @$pb.TagNumber(101)
  $core.String get s3Region => $_getSZ(44);
  @$pb.TagNumber(101)
  set s3Region($core.String value) => $_setString(44, value);
  @$pb.TagNumber(101)
  $core.bool hasS3Region() => $_has(44);
  @$pb.TagNumber(101)
  void clearS3Region() => $_clearField(101);

  /// Required when -dest s3parquet. Bucket must already exist on the
  /// endpoint; the daemon does not auto-create.
  @$pb.TagNumber(102)
  $core.String get s3Bucket => $_getSZ(45);
  @$pb.TagNumber(102)
  set s3Bucket($core.String value) => $_setString(45, value);
  @$pb.TagNumber(102)
  $core.bool hasS3Bucket() => $_has(45);
  @$pb.TagNumber(102)
  void clearS3Bucket() => $_clearField(102);

  /// Optional key-prefix WITHIN the bucket. Joined with the Hive-style
  /// partition segments (host=…/date=…/hour=…/<file>.parquet). Empty
  /// = files land at the bucket root level.
  @$pb.TagNumber(103)
  $core.String get s3Prefix => $_getSZ(46);
  @$pb.TagNumber(103)
  set s3Prefix($core.String value) => $_setString(46, value);
  @$pb.TagNumber(103)
  $core.bool hasS3Prefix() => $_has(46);
  @$pb.TagNumber(103)
  void clearS3Prefix() => $_clearField(103);

  /// Required when -dest s3parquet. Picked up from AWS_ACCESS_KEY_ID
  /// env if blank.
  @$pb.TagNumber(104)
  $core.String get s3AccessKey => $_getSZ(47);
  @$pb.TagNumber(104)
  set s3AccessKey($core.String value) => $_setString(47, value);
  @$pb.TagNumber(104)
  $core.bool hasS3AccessKey() => $_has(47);
  @$pb.TagNumber(104)
  void clearS3AccessKey() => $_clearField(104);

  /// Required when -dest s3parquet. Picked up from AWS_SECRET_ACCESS_KEY
  /// env if blank. Never logged.
  @$pb.TagNumber(105)
  $core.String get s3SecretKey => $_getSZ(48);
  @$pb.TagNumber(105)
  set s3SecretKey($core.String value) => $_setString(48, value);
  @$pb.TagNumber(105)
  $core.bool hasS3SecretKey() => $_has(48);
  @$pb.TagNumber(105)
  void clearS3SecretKey() => $_clearField(105);

  /// Skip the startup S3 BucketExists probe. The probe issues a
  /// HeadBucket, which requires the s3:ListBucket permission. Set true
  /// when the upload credential is deliberately scoped to s3:PutObject
  /// only (write-only key, e.g. a baked deployment credential) so the
  /// daemon can start without list permission. Default false keeps the
  /// fail-fast probe for normal deployments.
  @$pb.TagNumber(106)
  $core.bool get s3SkipBucketProbe => $_getBF(49);
  @$pb.TagNumber(106)
  set s3SkipBucketProbe($core.bool value) => $_setBool(49, value);
  @$pb.TagNumber(106)
  $core.bool hasS3SkipBucketProbe() => $_has(49);
  @$pb.TagNumber(106)
  void clearS3SkipBucketProbe() => $_clearField(106);

  /// Allow a plaintext http:// S3 endpoint. The credential and every
  /// uploaded object would cross the network in the clear, so the daemon
  /// refuses http:// unless this is set; a bare host:port and https:// both
  /// use TLS. For local test fixtures only. Sets the xtcp2_s3_insecure gauge.
  @$pb.TagNumber(107)
  $core.bool get s3AllowInsecure => $_getBF(50);
  @$pb.TagNumber(107)
  set s3AllowInsecure($core.bool value) => $_setBool(50, value);
  @$pb.TagNumber(107)
  $core.bool hasS3AllowInsecure() => $_has(50);
  @$pb.TagNumber(107)
  void clearS3AllowInsecure() => $_clearField(107);

  /// PEM bundle of CA certificates to trust for the S3 endpoint, in addition
  /// to the system roots. For a private CA in front of an S3-compatible
  /// store. Empty = system roots only.
  @$pb.TagNumber(108)
  $core.String get s3CaFile => $_getSZ(51);
  @$pb.TagNumber(108)
  set s3CaFile($core.String value) => $_setString(51, value);
  @$pb.TagNumber(108)
  $core.bool hasS3CaFile() => $_has(51);
  @$pb.TagNumber(108)
  void clearS3CaFile() => $_clearField(108);

  /// Soft cap on the in-memory Parquet builder's accumulated
  /// uncompressed row bytes before the worker finalizes the file and
  /// uploads. Default 0 → 63 MiB (S3ParquetFlushThresholdBytesCst).
  /// Operators tune down for faster file rotation (more S3 PUTs,
  /// smaller per-file query latency) or up for fewer larger files
  /// (better compression ratio, more memory).
  @$pb.TagNumber(110)
  $core.int get s3ParquetFlushThresholdBytes => $_getIZ(52);
  @$pb.TagNumber(110)
  set s3ParquetFlushThresholdBytes($core.int value) =>
      $_setUnsignedInt32(52, value);
  @$pb.TagNumber(110)
  $core.bool hasS3ParquetFlushThresholdBytes() => $_has(52);
  @$pb.TagNumber(110)
  void clearS3ParquetFlushThresholdBytes() => $_clearField(110);

  /// s3parquet staleness ceiling: force-flush the in-memory Parquet object
  /// after this long even if it hasn't reached the byte cap, bounding upload
  /// latency for low-volume hosts. 0 = derive as max(poll_frequency, 30m).
  @$pb.TagNumber(111)
  $1.Duration get s3FlushInterval => $_getN(53);
  @$pb.TagNumber(111)
  set s3FlushInterval($1.Duration value) => $_setField(111, value);
  @$pb.TagNumber(111)
  $core.bool hasS3FlushInterval() => $_has(53);
  @$pb.TagNumber(111)
  void clearS3FlushInterval() => $_clearField(111);
  @$pb.TagNumber(111)
  $1.Duration ensureS3FlushInterval() => $_ensure(53);

  /// Maximum jitter as a percent of s3_flush_interval, applied to the first
  /// timed flush and each interval so the fleet doesn't ceiling-flush in
  /// lockstep. 0 disables. Default 20.
  @$pb.TagNumber(112)
  $core.int get s3FlushJitterPct => $_getIZ(54);
  @$pb.TagNumber(112)
  set s3FlushJitterPct($core.int value) => $_setUnsignedInt32(54, value);
  @$pb.TagNumber(112)
  $core.bool hasS3FlushJitterPct() => $_has(54);
  @$pb.TagNumber(112)
  void clearS3FlushJitterPct() => $_clearField(112);

  /// Per-object downward jitter as a percent of the s3parquet byte cap: each
  /// object finalizes at threshold*(1 - rand[0,pct/100]), de-syncing the
  /// size-cap upload path even under uniform load. Downward-only, so an
  /// object never exceeds the in-memory byte bound. 0 disables. Default 20.
  @$pb.TagNumber(113)
  $core.int get s3FlushThresholdJitterPct => $_getIZ(55);
  @$pb.TagNumber(113)
  set s3FlushThresholdJitterPct($core.int value) =>
      $_setUnsignedInt32(55, value);
  @$pb.TagNumber(113)
  $core.bool hasS3FlushThresholdJitterPct() => $_has(55);
  @$pb.TagNumber(113)
  void clearS3FlushThresholdJitterPct() => $_clearField(113);

  /// Maximum S3 upload attempts (original + retries) before dropping the
  /// object. Retries use full-jitter exponential backoff. Default 10.
  @$pb.TagNumber(114)
  $core.int get s3UploadMaxAttempts => $_getIZ(56);
  @$pb.TagNumber(114)
  set s3UploadMaxAttempts($core.int value) => $_setUnsignedInt32(56, value);
  @$pb.TagNumber(114)
  $core.bool hasS3UploadMaxAttempts() => $_has(56);
  @$pb.TagNumber(114)
  void clearS3UploadMaxAttempts() => $_clearField(114);

  /// Cap on a single upload retry's backoff window (full jitter draws in
  /// [0, window], window grows exponentially up to this cap). 0 = derive as
  /// clamp(poll_frequency/10, 1s, 1h).
  @$pb.TagNumber(115)
  $1.Duration get s3UploadBackoffCap => $_getN(57);
  @$pb.TagNumber(115)
  set s3UploadBackoffCap($1.Duration value) => $_setField(115, value);
  @$pb.TagNumber(115)
  $core.bool hasS3UploadBackoffCap() => $_has(57);
  @$pb.TagNumber(115)
  void clearS3UploadBackoffCap() => $_clearField(115);
  @$pb.TagNumber(115)
  $1.Duration ensureS3UploadBackoffCap() => $_ensure(57);

  /// Envelopes queued between the poller and the S3 worker. Past this depth
  /// the oldest is dropped (xtcp_s3_dropped_total{reason="queue_depth"}), so
  /// an S3 outage never blocks polling. 0 = 16.
  @$pb.TagNumber(116)
  $core.int get s3QueueDepth => $_getIZ(58);
  @$pb.TagNumber(116)
  set s3QueueDepth($core.int value) => $_setUnsignedInt32(58, value);
  @$pb.TagNumber(116)
  $core.bool hasS3QueueDepth() => $_has(58);
  @$pb.TagNumber(116)
  void clearS3QueueDepth() => $_clearField(116);

  /// Marshaled envelope bytes the S3 queue may hold. Past this the oldest
  /// envelope is dropped (reason="buffered_bytes"); the newest is always
  /// kept. 0 = no byte bound (the depth bound alone). Flag default 64 MiB.
  @$pb.TagNumber(117)
  $fixnum.Int64 get s3MaxBufferedBytes => $_getI64(59);
  @$pb.TagNumber(117)
  set s3MaxBufferedBytes($fixnum.Int64 value) => $_setInt64(59, value);
  @$pb.TagNumber(117)
  $core.bool hasS3MaxBufferedBytes() => $_has(59);
  @$pb.TagNumber(117)
  void clearS3MaxBufferedBytes() => $_clearField(117);

  /// Directory where Parquet objects that failed to upload are kept and
  /// retried in the background, oldest first, until S3 accepts them. Empty
  /// = no spill: a failed object is dropped after s3_upload_max_attempts.
  /// With a spill dir the worker tries each upload once and spills on
  /// failure, so it keeps draining the queue during an outage. One daemon
  /// per directory.
  @$pb.TagNumber(118)
  $core.String get s3SpillDir => $_getSZ(60);
  @$pb.TagNumber(118)
  set s3SpillDir($core.String value) => $_setString(60, value);
  @$pb.TagNumber(118)
  $core.bool hasS3SpillDir() => $_has(60);
  @$pb.TagNumber(118)
  void clearS3SpillDir() => $_clearField(118);

  /// Bytes the spill directory may hold. Past this the oldest spilled
  /// object is deleted (xtcp_s3_spill_total{result="evicted"}). 0 = 1 GiB.
  @$pb.TagNumber(119)
  $fixnum.Int64 get s3SpillMaxBytes => $_getI64(61);
  @$pb.TagNumber(119)
  set s3SpillMaxBytes($fixnum.Int64 value) => $_setInt64(61, value);
  @$pb.TagNumber(119)
  $core.bool hasS3SpillMaxBytes() => $_has(61);
  @$pb.TagNumber(119)
  void clearS3SpillMaxBytes() => $_clearField(119);

  /// Deadline on a single tcp-destination write (and dial), bounding a wedged
  /// route to the timeout instead of the TCP retransmit window (~15.4 min at
  /// the prod-default tcp_retries2=15). 0 = 30s.
  @$pb.TagNumber(120)
  $1.Duration get tcpWriteTimeout => $_getN(62);
  @$pb.TagNumber(120)
  set tcpWriteTimeout($1.Duration value) => $_setField(120, value);
  @$pb.TagNumber(120)
  $core.bool hasTcpWriteTimeout() => $_has(62);
  @$pb.TagNumber(120)
  void clearTcpWriteTimeout() => $_clearField(120);
  @$pb.TagNumber(120)
  $1.Duration ensureTcpWriteTimeout() => $_ensure(62);

  /// Envelopes queued between the poller and the tcp worker. Past this depth
  /// the oldest is dropped (xtcp_tcp_dropped_total{reason="queue_depth"}), so
  /// a wedged sink never blocks polling. 0 = 16.
  @$pb.TagNumber(121)
  $core.int get tcpQueueDepth => $_getIZ(63);
  @$pb.TagNumber(121)
  set tcpQueueDepth($core.int value) => $_setUnsignedInt32(63, value);
  @$pb.TagNumber(121)
  $core.bool hasTcpQueueDepth() => $_has(63);
  @$pb.TagNumber(121)
  void clearTcpQueueDepth() => $_clearField(121);

  /// Marshaled envelope bytes the tcp queue may hold. Past this the oldest
  /// envelope is dropped (reason="buffered_bytes"); the newest is always
  /// kept. 0 = no byte bound (the depth bound alone).
  @$pb.TagNumber(122)
  $fixnum.Int64 get tcpMaxBufferedBytes => $_getI64(64);
  @$pb.TagNumber(122)
  set tcpMaxBufferedBytes($fixnum.Int64 value) => $_setInt64(64, value);
  @$pb.TagNumber(122)
  $core.bool hasTcpMaxBufferedBytes() => $_has(64);
  @$pb.TagNumber(122)
  void clearTcpMaxBufferedBytes() => $_clearField(122);

  /// Hostname override. When empty the daemon uses os.Hostname(); set this to
  /// stamp an explicit hostname on records — required in containers, where
  /// os.Hostname() returns the container id, not the host. Set via -hostname
  /// flag or XTCP_HOSTNAME env (NOT HOSTNAME, which Docker sets to the
  /// container id).
  @$pb.TagNumber(130)
  $core.String get hostname => $_getSZ(65);
  @$pb.TagNumber(130)
  set hostname($core.String value) => $_setString(65, value);
  @$pb.TagNumber(130)
  $core.bool hasHostname() => $_has(65);
  @$pb.TagNumber(130)
  void clearHostname() => $_clearField(130);

  /// Deployment grouping / facility this daemon runs in (data center, PoP,
  /// region, site, …). Generic; stamped on every record's `location` field.
  /// Set via -location flag or LOCATION env.
  @$pb.TagNumber(131)
  $core.String get location => $_getSZ(66);
  @$pb.TagNumber(131)
  set location($core.String value) => $_setString(66, value);
  @$pb.TagNumber(131)
  $core.bool hasLocation() => $_has(66);
  @$pb.TagNumber(131)
  void clearLocation() => $_clearField(131);

  /// Label applied to the protobuf
  @$pb.TagNumber(132)
  $core.String get label => $_getSZ(67);
  @$pb.TagNumber(132)
  set label($core.String value) => $_setString(67, value);
  @$pb.TagNumber(132)
  $core.bool hasLabel() => $_has(67);
  @$pb.TagNumber(132)
  void clearLabel() => $_clearField(132);

  /// Tag applied to the protobuf
  @$pb.TagNumber(133)
  $core.String get tag => $_getSZ(68);
  @$pb.TagNumber(133)
  set tag($core.String value) => $_setString(68, value);
  @$pb.TagNumber(133)
  $core.bool hasTag() => $_has(68);
  @$pb.TagNumber(133)
  void clearTag() => $_clearField(133);

  /// Daemon build provenance stamped on every record's `daemon_version` field
  /// (git commit / date / version). Populated by the daemon from -ldflags build
  /// vars, not a user flag; informational only (debugging which binary produced a
  /// row). See XtcpFlatRecord.daemon_version.
  @$pb.TagNumber(134)
  $core.String get daemonVersion => $_getSZ(69);
  @$pb.TagNumber(134)
  set daemonVersion($core.String value) => $_setString(69, value);
  @$pb.TagNumber(134)
  $core.bool hasDaemonVersion() => $_has(69);
  @$pb.TagNumber(134)
  void clearDaemonVersion() => $_clearField(134);

  /// Outgoing IPv4 TTL for xtcp2's own TCP listeners (Prometheus + gRPC).
  /// 0 = kernel default. A low value (e.g. 3) keeps replies from travelling
  /// far if the host is unexpectedly internet-exposed — the per-listener
  /// analogue of the host nftables TTL clamp. Set via -ipv4Ttl / IPV4_TTL.
  /// (cf. prometheus/exporter-toolkit#396.)
  @$pb.TagNumber(150)
  $core.int get ipv4Ttl => $_getIZ(70);
  @$pb.TagNumber(150)
  set ipv4Ttl($core.int value) => $_setUnsignedInt32(70, value);
  @$pb.TagNumber(150)
  $core.bool hasIpv4Ttl() => $_has(70);
  @$pb.TagNumber(150)
  void clearIpv4Ttl() => $_clearField(150);

  /// Outgoing IPv6 unicast hop limit for xtcp2's own TCP listeners. 0 = kernel
  /// default. Same intent as ipv4_ttl. Set via -ipv6HopLimit / IPV6_HOP_LIMIT.
  @$pb.TagNumber(151)
  $core.int get ipv6HopLimit => $_getIZ(71);
  @$pb.TagNumber(151)
  set ipv6HopLimit($core.int value) => $_setUnsignedInt32(71, value);
  @$pb.TagNumber(151)
  $core.bool hasIpv6HopLimit() => $_has(71);
  @$pb.TagNumber(151)
  void clearIpv6HopLimit() => $_clearField(151);

  /// Authentication for xtcp2's own listener surfaces (gRPC and the
  /// Prometheus/health/pprof listener). When admin_listener_auth is unset this
  /// credential reaches every method, as before. When it is set, this becomes
  /// the read credential: it reaches only methods marked ACCESS_READ.
  /// Secrets are redacted from every ConfigService response.
  @$pb.TagNumber(152)
  ListenerAuth get listenerAuth => $_getN(72);
  @$pb.TagNumber(152)
  set listenerAuth(ListenerAuth value) => $_setField(152, value);
  @$pb.TagNumber(152)
  $core.bool hasListenerAuth() => $_has(72);
  @$pb.TagNumber(152)
  void clearListenerAuth() => $_clearField(152);
  @$pb.TagNumber(152)
  ListenerAuth ensureListenerAuth() => $_ensure(72);

  /// Prometheus / pprof / health listener endpoint. When unset, the daemon
  /// keeps the legacy TCP behavior from -promListen / PROM_LISTEN.
  @$pb.TagNumber(153)
  ListenerEndpoint get prometheusListener => $_getN(73);
  @$pb.TagNumber(153)
  set prometheusListener(ListenerEndpoint value) => $_setField(153, value);
  @$pb.TagNumber(153)
  $core.bool hasPrometheusListener() => $_has(73);
  @$pb.TagNumber(153)
  void clearPrometheusListener() => $_clearField(153);
  @$pb.TagNumber(153)
  ListenerEndpoint ensurePrometheusListener() => $_ensure(73);

  /// Admin credential. When set, ACCESS_ADMIN methods (ConfigService.Set, the
  /// runtime triggers, link-monitor rebaseline, /debug/pprof) require it, and
  /// it also reaches every ACCESS_READ method. Unset keeps the single shared
  /// listener_auth behaviour. Secrets are redacted from ConfigService
  /// responses.
  @$pb.TagNumber(154)
  ListenerAuth get adminListenerAuth => $_getN(74);
  @$pb.TagNumber(154)
  set adminListenerAuth(ListenerAuth value) => $_setField(154, value);
  @$pb.TagNumber(154)
  $core.bool hasAdminListenerAuth() => $_has(74);
  @$pb.TagNumber(154)
  void clearAdminListenerAuth() => $_clearField(154);
  @$pb.TagNumber(154)
  ListenerAuth ensureAdminListenerAuth() => $_ensure(74);

  /// GRPC listening port
  /// Legacy: the gRPC port when -grpcPort (or GRPC_PORT) expands into a
  /// listener. 0 when the listener model configures gRPC.
  @$pb.TagNumber(160)
  $core.int get grpcPort => $_getIZ(75);
  @$pb.TagNumber(160)
  set grpcPort($core.int value) => $_setUnsignedInt32(75, value);
  @$pb.TagNumber(160)
  $core.bool hasGrpcPort() => $_has(75);
  @$pb.TagNumber(160)
  void clearGrpcPort() => $_clearField(160);

  /// gRPC listener endpoint. When unset, the daemon keeps the legacy TCP
  /// behavior derived from grpc_port.
  @$pb.TagNumber(161)
  ListenerEndpoint get grpcListener => $_getN(76);
  @$pb.TagNumber(161)
  set grpcListener(ListenerEndpoint value) => $_setField(161, value);
  @$pb.TagNumber(161)
  $core.bool hasGrpcListener() => $_has(76);
  @$pb.TagNumber(161)
  void clearGrpcListener() => $_clearField(161);
  @$pb.TagNumber(161)
  ListenerEndpoint ensureGrpcListener() => $_ensure(76);

  /// Every listener the daemon opens (-listener, LISTENERS). Empty means the
  /// default: one UDS, /run/xtcp2/metrics.sock mode 0600, raw bearer auth,
  /// serving health, metrics and metrics-detail. The legacy -promListen*,
  /// -grpc* and -linkMonitorIPListen flags expand into entries here.
  @$pb.TagNumber(162)
  $pb.PbList<Listener> get listeners => $_getList(77);

  /// Pyroscope continuous-profiling server URL (e.g.
  /// http://127.0.0.1:4040). When set, the daemon streams CPU,
  /// memory, goroutine, mutex, and block profiles to that endpoint.
  /// Empty disables the agent — no overhead in production runs that
  /// don't need it. Operators bring up a Pyroscope OSS server (or
  /// Grafana Cloud Pyroscope) and point xtcp2 at it for live profile
  /// data without restarts.
  @$pb.TagNumber(170)
  $core.String get pyroscopeUrl => $_getSZ(78);
  @$pb.TagNumber(170)
  set pyroscopeUrl($core.String value) => $_setString(78, value);
  @$pb.TagNumber(170)
  $core.bool hasPyroscopeUrl() => $_has(78);
  @$pb.TagNumber(170)
  void clearPyroscopeUrl() => $_clearField(170);

  /// Application name registered with the Pyroscope server (the
  /// "application" facet in the Pyroscope UI). Empty → "xtcp2".
  /// Set per fleet/role for multi-host environments
  /// (e.g. "xtcp2.prod.iad", "xtcp2.staging.fra").
  @$pb.TagNumber(171)
  $core.String get pyroscopeAppName => $_getSZ(79);
  @$pb.TagNumber(171)
  set pyroscopeAppName($core.String value) => $_setString(79, value);
  @$pb.TagNumber(171)
  $core.bool hasPyroscopeAppName() => $_has(79);
  @$pb.TagNumber(171)
  void clearPyroscopeAppName() => $_clearField(171);

  /// CPU profile sampling rate in Hz. Default 100. The Pyroscope
  /// agent uses this to call runtime.SetCPUProfileRate at startup.
  @$pb.TagNumber(172)
  $core.int get pyroscopeSampleHz => $_getIZ(80);
  @$pb.TagNumber(172)
  set pyroscopeSampleHz($core.int value) => $_setUnsignedInt32(80, value);
  @$pb.TagNumber(172)
  $core.bool hasPyroscopeSampleHz() => $_has(80);
  @$pb.TagNumber(172)
  void clearPyroscopeSampleHz() => $_clearField(172);

  /// Profile upload interval (seconds between batched profile
  /// pushes). Default 15 s.
  @$pb.TagNumber(173)
  $core.int get pyroscopeUploadIntervalSec => $_getIZ(81);
  @$pb.TagNumber(173)
  set pyroscopeUploadIntervalSec($core.int value) =>
      $_setUnsignedInt32(81, value);
  @$pb.TagNumber(173)
  $core.bool hasPyroscopeUploadIntervalSec() => $_has(81);
  @$pb.TagNumber(173)
  void clearPyroscopeUploadIntervalSec() => $_clearField(173);

  /// -- container (200-209)
  /// Resolve each socket's owning container id from its cgroup v2 id
  /// (inet_diag_cgroup_id, record field 2003) — sets the record's
  /// container_id / container_runtime. Set via -resolveContainerId flag or
  /// CONTAINER_ID_RESOLVE env. Needs /sys/fs/cgroup readable (mount it and run
  /// --cgroupns=host in a container).
  @$pb.TagNumber(200)
  $core.bool get resolveContainerId => $_getBF(82);
  @$pb.TagNumber(200)
  set resolveContainerId($core.bool value) => $_setBool(82, value);
  @$pb.TagNumber(200)
  $core.bool hasResolveContainerId() => $_has(82);
  @$pb.TagNumber(200)
  void clearResolveContainerId() => $_clearField(200);

  /// Enrich container/netns labels (container_id/name/image/runtime, netns name)
  /// by joining the socket's owning netns inode against the Docker Engine API
  /// index over docker_socket_path. Default false.
  @$pb.TagNumber(201)
  $core.bool get enrichContainerEnable => $_getBF(83);
  @$pb.TagNumber(201)
  set enrichContainerEnable($core.bool value) => $_setBool(83, value);
  @$pb.TagNumber(201)
  $core.bool hasEnrichContainerEnable() => $_has(83);
  @$pb.TagNumber(201)
  void clearEnrichContainerEnable() => $_clearField(201);

  /// Docker Engine API unix socket. Default "/run/docker.sock".
  @$pb.TagNumber(202)
  $core.String get dockerSocketPath => $_getSZ(84);
  @$pb.TagNumber(202)
  set dockerSocketPath($core.String value) => $_setString(84, value);
  @$pb.TagNumber(202)
  $core.bool hasDockerSocketPath() => $_has(84);
  @$pb.TagNumber(202)
  void clearDockerSocketPath() => $_clearField(202);

  /// -- lldp (210-219)
  /// Enrich per-uplink LLDP neighbor labels by reading the lldpd control socket
  /// (lldpd_socket_path) once at startup. Default false.
  @$pb.TagNumber(210)
  $core.bool get enrichLldpEnable => $_getBF(85);
  @$pb.TagNumber(210)
  set enrichLldpEnable($core.bool value) => $_setBool(85, value);
  @$pb.TagNumber(210)
  $core.bool hasEnrichLldpEnable() => $_has(85);
  @$pb.TagNumber(210)
  void clearEnrichLldpEnable() => $_clearField(210);

  /// lldpd control socket. Default "/run/lldpd.socket".
  @$pb.TagNumber(211)
  $core.String get lldpdSocketPath => $_getSZ(86);
  @$pb.TagNumber(211)
  set lldpdSocketPath($core.String value) => $_setString(86, value);
  @$pb.TagNumber(211)
  $core.bool hasLldpdSocketPath() => $_has(86);
  @$pb.TagNumber(211)
  void clearLldpdSocketPath() => $_clearField(211);

  /// Optional lldpd version hint ("1.0.13"/"1.0.18") selecting the struct-layout
  /// descriptor for the wire parser. Empty = auto-detect. Default "".
  @$pb.TagNumber(212)
  $core.String get lldpdVersionHint => $_getSZ(87);
  @$pb.TagNumber(212)
  set lldpdVersionHint($core.String value) => $_setString(87, value);
  @$pb.TagNumber(212)
  $core.bool hasLldpdVersionHint() => $_has(87);
  @$pb.TagNumber(212)
  void clearLldpdVersionHint() => $_clearField(212);

  /// -- nic (220-229)
  /// Enrich per-uplink NIC labels (driver/model/pci/speed/firmware) from sysfs +
  /// the ethtool ioctl once at startup. Default false.
  @$pb.TagNumber(220)
  $core.bool get enrichNicEnable => $_getBF(88);
  @$pb.TagNumber(220)
  set enrichNicEnable($core.bool value) => $_setBool(88, value);
  @$pb.TagNumber(220)
  $core.bool hasEnrichNicEnable() => $_has(88);
  @$pb.TagNumber(220)
  void clearEnrichNicEnable() => $_clearField(220);

  /// Number of host uplink slots to populate (dual-homed hosts = 2). Default 2.
  @$pb.TagNumber(221)
  $core.int get uplinkCount => $_getIZ(89);
  @$pb.TagNumber(221)
  set uplinkCount($core.int value) => $_setUnsignedInt32(89, value);
  @$pb.TagNumber(221)
  $core.bool hasUplinkCount() => $_has(89);
  @$pb.TagNumber(221)
  void clearUplinkCount() => $_clearField(221);

  /// Explicit uplink interface names, slot order. Empty = auto-detect from the
  /// default IPv4/IPv6 routes.
  @$pb.TagNumber(222)
  $pb.PbList<$core.String> get uplinkInterfaces => $_getList(90);

  /// -- nsid (230-239)
  /// Populate nsid (record field 32) best-effort via RTM_GETNSID. Usually 0 for
  /// Docker/containerd namespaces. Default false.
  @$pb.TagNumber(230)
  $core.bool get populateNsid => $_getBF(91);
  @$pb.TagNumber(230)
  set populateNsid($core.bool value) => $_setBool(91, value);
  @$pb.TagNumber(230)
  $core.bool hasPopulateNsid() => $_has(91);
  @$pb.TagNumber(230)
  void clearPopulateNsid() => $_clearField(230);

  /// -- asn (240-244)
  /// Enrich the destination IP's ASN (record field 320) and network owner
  /// (322) by longest-prefix-matching it against the ipfeed-collector Parquet
  /// artifact (loaded into an in-process trie by pkg/ipasn). Non-fatal: when
  /// enabled but asn_db_path is missing/unreadable, xtcp2 logs, bumps a counter,
  /// and leaves both columns empty. Default false.
  @$pb.TagNumber(240)
  $core.bool get enrichAsnEnable => $_getBF(92);
  @$pb.TagNumber(240)
  set enrichAsnEnable($core.bool value) => $_setBool(92, value);
  @$pb.TagNumber(240)
  $core.bool hasEnrichAsnEnable() => $_has(92);
  @$pb.TagNumber(240)
  void clearEnrichAsnEnable() => $_clearField(240);

  /// Path to the ipfeed-collector Parquet artifact (prefix -> {asn,
  /// network_owner}). Default "".
  @$pb.TagNumber(241)
  $core.String get asnDbPath => $_getSZ(93);
  @$pb.TagNumber(241)
  set asnDbPath($core.String value) => $_setString(93, value);
  @$pb.TagNumber(241)
  $core.bool hasAsnDbPath() => $_has(93);
  @$pb.TagNumber(241)
  void clearAsnDbPath() => $_clearField(241);

  /// How often to reload asn_db_path in the background so a refreshed artifact
  /// is picked up without a restart. 0 = load once at startup, never reload.
  @$pb.TagNumber(242)
  $1.Duration get asnRefreshInterval => $_getN(94);
  @$pb.TagNumber(242)
  set asnRefreshInterval($1.Duration value) => $_setField(242, value);
  @$pb.TagNumber(242)
  $core.bool hasAsnRefreshInterval() => $_has(94);
  @$pb.TagNumber(242)
  void clearAsnRefreshInterval() => $_clearField(242);
  @$pb.TagNumber(242)
  $1.Duration ensureAsnRefreshInterval() => $_ensure(94);

  /// Optional zstd-compressed lookup artifact baked into the image and used at
  /// startup when no fresher writable cache is available. Default is supplied
  /// by the daemon CLI as /share/xtcp2/ipmeta/bootstrap.lookup.parquet.zst.
  @$pb.TagNumber(243)
  $core.String get ipmetaBootstrapPath => $_getSZ(95);
  @$pb.TagNumber(243)
  set ipmetaBootstrapPath($core.String value) => $_setString(95, value);
  @$pb.TagNumber(243)
  $core.bool hasIpmetaBootstrapPath() => $_has(95);
  @$pb.TagNumber(243)
  void clearIpmetaBootstrapPath() => $_clearField(243);

  /// Optional writable zstd-compressed lookup artifact used at startup before
  /// the image bootstrap and refreshed after successful asn_db_path reloads.
  /// The companion previous.lookup.parquet.zst in the same directory is kept
  /// as a recovery fallback.
  @$pb.TagNumber(244)
  $core.String get ipmetaCachePath => $_getSZ(96);
  @$pb.TagNumber(244)
  set ipmetaCachePath($core.String value) => $_setString(96, value);
  @$pb.TagNumber(244)
  $core.bool hasIpmetaCachePath() => $_has(96);
  @$pb.TagNumber(244)
  void clearIpmetaCachePath() => $_clearField(244);

  /// -- locality (245-249)
  /// Classify the destination IP's locality (record field 310) — self /
  /// local-subnet / remote — from each monitored network namespace's local
  /// addresses + routing table, discovered via rtnetlink (pkg/localnet). Also
  /// yields the egress interface (311/312) and the bound-interface name (300).
  /// Runs BEFORE the ASN lookup, so self/local-subnet destinations skip it.
  /// Non-fatal: a per-namespace discovery failure just leaves that namespace's
  /// sockets unclassified (and is retried with backoff). Default false.
  @$pb.TagNumber(245)
  $core.bool get enrichLocalityEnable => $_getBF(97);
  @$pb.TagNumber(245)
  set enrichLocalityEnable($core.bool value) => $_setBool(97, value);
  @$pb.TagNumber(245)
  $core.bool hasEnrichLocalityEnable() => $_has(97);
  @$pb.TagNumber(245)
  void clearEnrichLocalityEnable() => $_clearField(245);

  /// How often to re-discover local addresses/routes per namespace so runtime
  /// changes (interfaces up/down, routes added) are picked up. Newly-appeared
  /// namespaces are always snapshotted on the next reconcile regardless. 0 =
  /// discover once per namespace, never refresh. Daemon default 60s.
  @$pb.TagNumber(246)
  $1.Duration get localityRefreshInterval => $_getN(98);
  @$pb.TagNumber(246)
  set localityRefreshInterval($1.Duration value) => $_setField(246, value);
  @$pb.TagNumber(246)
  $core.bool hasLocalityRefreshInterval() => $_has(98);
  @$pb.TagNumber(246)
  void clearLocalityRefreshInterval() => $_clearField(246);
  @$pb.TagNumber(246)
  $1.Duration ensureLocalityRefreshInterval() => $_ensure(98);

  /// Keep each namespace's locality snapshot current from rtnetlink
  /// notifications (link, address and route changes) instead of waiting for
  /// the next refresh: an update shows within about a second.
  /// locality_refresh_interval then becomes the backstop, a resync taken
  /// after that long. Needs enrich_locality_enable. Default false.
  @$pb.TagNumber(247)
  $core.bool get localityEventsEnable => $_getBF(99);
  @$pb.TagNumber(247)
  set localityEventsEnable($core.bool value) => $_setBool(99, value);
  @$pb.TagNumber(247)
  $core.bool hasLocalityEventsEnable() => $_has(99);
  @$pb.TagNumber(247)
  void clearLocalityEventsEnable() => $_clearField(247);

  /// Physical link monitor; see LinkMonitorConfig.
  @$pb.TagNumber(250)
  LinkMonitorConfig get linkMonitor => $_getN(100);
  @$pb.TagNumber(250)
  set linkMonitor(LinkMonitorConfig value) => $_setField(250, value);
  @$pb.TagNumber(250)
  $core.bool hasLinkMonitor() => $_has(100);
  @$pb.TagNumber(250)
  void clearLinkMonitor() => $_clearField(250);
  @$pb.TagNumber(250)
  LinkMonitorConfig ensureLinkMonitor() => $_ensure(100);

  /// Export rtnetlink notifications (link, address, route, neigh, rule) as
  /// xtcp_netlink_events NetlinkEvent rows, one listener per monitored
  /// namespace (docs/netlink/events-export.md). Default false; the record
  /// path is untouched either way.
  @$pb.TagNumber(260)
  $core.bool get eventsEnable => $_getBF(101);
  @$pb.TagNumber(260)
  set eventsEnable($core.bool value) => $_setBool(101, value);
  @$pb.TagNumber(260)
  $core.bool hasEventsEnable() => $_has(101);
  @$pb.TagNumber(260)
  void clearEventsEnable() => $_clearField(260);

  /// The events destination, a destinations URL. v1 supports file: only:
  /// the registry's factories are single-dest (every one reads the record's
  /// dest at build), so the exporter owns its file sink; the factory
  /// generalization is the ClickHouse tier's measured need.
  @$pb.TagNumber(261)
  $core.String get eventsDest => $_getSZ(102);
  @$pb.TagNumber(261)
  set eventsDest($core.String value) => $_setString(102, value);
  @$pb.TagNumber(261)
  $core.bool hasEventsDest() => $_has(102);
  @$pb.TagNumber(261)
  void clearEventsDest() => $_clearField(261);

  /// Time between interval flushes of the events envelope. 0 = the
  /// compile-time default (EventsFlushIntervalCst in
  /// pkg/xtcp/events_export_policy.go; 1s, EXM's measurement — the locality
  /// consumer's own chosen latency).
  @$pb.TagNumber(262)
  $core.int get eventsFlushIntervalMs => $_getIZ(103);
  @$pb.TagNumber(262)
  set eventsFlushIntervalMs($core.int value) => $_setUnsignedInt32(103, value);
  @$pb.TagNumber(262)
  $core.bool hasEventsFlushIntervalMs() => $_has(103);
  @$pb.TagNumber(262)
  void clearEventsFlushIntervalMs() => $_clearField(262);

  /// Row-count cap: the envelope flushes when it holds this many rows.
  /// 0 = the compile-time default (EventsFlushThresholdRowsCst, 64 — the
  /// boot flood peak is 56 events per 100ms, so the cap fires first under
  /// load and the interval carries the lone event).
  @$pb.TagNumber(263)
  $core.int get eventsFlushThresholdRows => $_getIZ(104);
  @$pb.TagNumber(263)
  set eventsFlushThresholdRows($core.int value) =>
      $_setUnsignedInt32(104, value);
  @$pb.TagNumber(263)
  $core.bool hasEventsFlushThresholdRows() => $_has(104);
  @$pb.TagNumber(263)
  void clearEventsFlushThresholdRows() => $_clearField(263);

  /// Size cap on the in-flight envelope's marshalled size, in bytes
  /// (proto.SizeVT of the rows). 0 = the compile-time default
  /// (EventsFlushThresholdBytesCst, 64 KiB — measured bodies run
  /// 40-1548 bytes).
  @$pb.TagNumber(264)
  $core.int get eventsFlushThresholdBytes => $_getIZ(105);
  @$pb.TagNumber(264)
  set eventsFlushThresholdBytes($core.int value) =>
      $_setUnsignedInt32(105, value);
  @$pb.TagNumber(264)
  $core.bool hasEventsFlushThresholdBytes() => $_has(105);
  @$pb.TagNumber(264)
  void clearEventsFlushThresholdBytes() => $_clearField(264);
}

class EnabledDeserializers extends $pb.GeneratedMessage {
  factory EnabledDeserializers({
    $core.Iterable<$core.MapEntry<$core.String, $core.bool>>? enabled,
  }) {
    final result = EnabledDeserializers._();
    if (enabled != null) result.enabled.addEntries(enabled);
    return result;
  }

  EnabledDeserializers._();

  factory EnabledDeserializers.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EnabledDeserializers()..mergeFromBuffer(data, registry);
  factory EnabledDeserializers.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      EnabledDeserializers()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'EnabledDeserializers',
      package: const $pb.PackageName(_omitMessageNames ? '' : 'xtcp_config.v1'),
      createEmptyInstance: EnabledDeserializers.$_createMessage)
    ..m<$core.String, $core.bool>(1, _omitFieldNames ? '' : 'enabled',
        entryClassName: 'EnabledDeserializers.EnabledEntry',
        keyFieldType: $pb.PbFieldType.OS,
        valueFieldType: $pb.PbFieldType.OB,
        packageName: const $pb.PackageName('xtcp_config.v1'))
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EnabledDeserializers clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  EnabledDeserializers copyWith(void Function(EnabledDeserializers) updates) =>
      super.copyWith((message) => updates(message as EnabledDeserializers))
          as EnabledDeserializers;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated(
      'Use EnabledDeserializers() / EnabledDeserializers.new instead')
  static EnabledDeserializers create() => EnabledDeserializers._();
  static $pb.GeneratedMessage $_createMessage() => EnabledDeserializers._();
  @$core.override
  EnabledDeserializers createEmptyInstance() => EnabledDeserializers._();
  @$core.pragma('dart2js:noInline')
  static EnabledDeserializers getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<EnabledDeserializers>(
          EnabledDeserializers.$_createMessage);
  static EnabledDeserializers? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbMap<$core.String, $core.bool> get enabled => $_getMap(0);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
