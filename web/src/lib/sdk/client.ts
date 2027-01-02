/**
 * magpie
 * (devel)
 * DO NOT MODIFY - This file has been generated using oazapfts.
 * See https://www.npmjs.com/package/oazapfts
 */
import * as Oazapfts from "@oazapfts/runtime";
import * as QS from "@oazapfts/runtime/query";
export const defaults: Oazapfts.Defaults<Oazapfts.CustomHeaders> = {
    headers: {},
    baseUrl: "/"
};
const oazapfts = Oazapfts.runtime(defaults);
export const servers = {};
export type TitleAccessResponse = {
    manageFiles: boolean;
};
export type Field = {
    /** Name of the JSON field or parameter, such as members[0].userId */
    field: string;
    message: string;
};
export type Problem = {
    /** Stable text for programs */
    code: string;
    /** Text for a person */
    detail?: string;
    /** Wrong fields of the input */
    errors?: Field[];
    requestId: string;
    status: number;
    title: string;
};
export type BlocklistReason = "BLOCKED_FILE" | "METADATA_TIMEOUT" | "STALLED" | "IMPORT_FAILED" | "DOWNLOAD_FAILED" | "USER" | "ISSUE" | "MIGRATED";
export type BlocklistEntryResponse = {
    at: string;
    expiresAt?: string;
    id: string;
    indexer: string;
    infoHash: string;
    reason: BlocklistReason;
    releaseName: string;
    title: string;
    titleName: string;
};
export type FormatSpecKind = "RELEASE_TITLE" | "RELEASE_GROUP" | "EDITION" | "SOURCE" | "RESOLUTION" | "QUALITY_MODIFIER" | "LANGUAGE" | "INDEXER_FLAG" | "RELEASE_TYPE" | "SIZE" | "YEAR";
export type FormatSpecDto = {
    kind: FormatSpecKind;
    max: number;
    min: number;
    name: string;
    negate: boolean;
    required: boolean;
    value: string;
};
export type CustomFormatResponse = {
    id: string;
    includeWhenRenaming: boolean;
    name: string;
    specs: FormatSpecDto[];
    trashId?: string;
};
export type CustomFormatRequest = {
    includeWhenRenaming: boolean;
    name: string;
    specs: FormatSpecDto[];
};
export type BlockTermRequest = {
    term: string;
};
export type UpdateCustomFormatRequest = {
    includeWhenRenaming: boolean;
    name: string;
    specs: FormatSpecDto[];
};
export type Quality = {
    id: number;
    name: string;
    resolution: number;
    revision: number;
    source: string;
};
export type CutoffStatusResponse = {
    cfScore: number;
    cutoffMet: boolean;
    file: string;
    quality: Quality;
    upgradesAllowed: boolean;
};
export type SeedingMode = "SEED_UNTIL_GOALS" | "DONT_SEED";
export type DownloadOptionsResponse = {
    blockedFilesEnabled: boolean;
    blockedPatterns: string[];
    metadataTimeoutMinutes: number;
    seedDays: number;
    seedRatio: number;
    seedingMode: SeedingMode;
    stalledLimitMinutes: number;
};
export type DownloadOptionsRequest = {
    blockedFilesEnabled: boolean;
    blockedPatterns: string[];
    metadataTimeoutMinutes: number;
    seedDays: number;
    seedRatio: number;
    seedingMode: SeedingMode;
    stalledLimitMinutes: number;
};
export type DownloadState = "AWAITING_METADATA" | "DOWNLOADING" | "STALLED" | "COMPLETED" | "SEEDING" | "IMPORTED" | "IMPORT_PENDING_USER" | "IMPORT_FAILED" | "FAILED" | "REMOVED";
export type SearchTrigger = "RSS" | "AUTO" | "USER_AUTO" | "INTERACTIVE" | "REGRAB";
export type DownloadResponse = {
    cfScore: number;
    completedAt?: string;
    episodes: string[];
    etaSeconds: number;
    grabbedAt: string;
    id: string;
    indexer: string;
    infoHash: string;
    "override": boolean;
    progress: number;
    quality: Quality;
    ratio: number;
    releaseName: string;
    search?: string;
    seedingMode: SeedingMode;
    sizeBytes: number;
    speedBps: number;
    state: DownloadState;
    title: string;
    titleName: string;
    trigger: SearchTrigger;
    uploadBps: number;
};
export type IndexerOptionsResponse = {
    resultCacheMinutes: number;
    searchTimeoutSeconds: number;
    syncIntervalMinutes: number;
};
export type IndexerOptionsRequest = {
    resultCacheMinutes: number;
    searchTimeoutSeconds: number;
    syncIntervalMinutes: number;
};
export type TorznabParam = "QUERY" | "IMDB_ID" | "TMDB_ID" | "TVDB_ID" | "SEASON" | "EPISODE" | "YEAR";
export type IndexerCapsResponse = {
    categories: number[];
    movieParams: TorznabParam[];
    movieSearch: boolean;
    tvParams: TorznabParam[];
    tvSearch: boolean;
};
export type IndexerPrivacy = "PUBLIC" | "SEMI_PRIVATE" | "PRIVATE";
export type SeedingOverride = "USE_GLOBAL" | "SEED_UNTIL_GOALS" | "DONT_SEED";
export type IndexerStatus = "OK" | "FAILING" | "GONE";
export type IndexerResponse = {
    averageResponseMs: number;
    caps: IndexerCapsResponse;
    failingSince?: string;
    id: number;
    lastError: string;
    lastOkAt?: string;
    minSeeders: number;
    name: string;
    priority: number;
    privacy: IndexerPrivacy;
    seedDays?: number;
    seedRatio?: number;
    seedingOverride: SeedingOverride;
    status: IndexerStatus;
};
export type IndexerListResponse = {
    indexers: IndexerResponse[];
    lastSyncedAt?: string;
    prowlarrUrl: string;
    syncError?: string;
};
export type UpdateIndexerRequest = {
    minSeeders: number;
    priority: number;
    seedDays?: number;
    seedRatio?: number;
    seedingOverride: SeedingOverride;
};
export type QualityPreset = "720P" | "1080P" | "2160P";
export type ProfileSummaryResponse = {
    id: string;
    name: string;
    preset?: QualityPreset;
    trashProfileId?: string;
    upgradeAllowed: boolean;
};
export type FormatScoreRequest = {
    formatId: string;
    score: number;
};
export type ProfileItemRequest = {
    allowed: boolean;
    groupName?: string;
    maxMbPerMin: number;
    minMbPerMin: number;
    preferredMbPerMin: number;
    qualityIds: number[];
};
export type PropersMode = "PREFER_AND_UPGRADE" | "DO_NOT_UPGRADE" | "DO_NOT_PREFER";
export type ProfileRequest = {
    cutoff: number;
    cutoffFormatScore: number;
    formatScores: FormatScoreRequest[];
    items: ProfileItemRequest[];
    minFormatScore: number;
    minUpgradeFormatScore: number;
    name: string;
    propersMode: PropersMode;
    upgradeAllowed: boolean;
};
export type FormatScoreResponse = {
    formatId: string;
    name: string;
    score: number;
    userOverride: boolean;
};
export type QualityGroupResponse = {
    id: number;
    name: string;
};
export type QualityResponse = {
    id: number;
    name: string;
    resolution: number;
    source: string;
};
export type ProfileItemResponse = {
    allowed: boolean;
    group?: QualityGroupResponse;
    maxMbPerMin: number;
    minMbPerMin: number;
    preferredMbPerMin: number;
    qualities: QualityResponse[];
};
export type ProfileResponse = {
    cutoff: number;
    cutoffFormatScore: number;
    formatScores: FormatScoreResponse[];
    id: string;
    items: ProfileItemResponse[];
    minFormatScore: number;
    minUpgradeFormatScore: number;
    name: string;
    preset?: QualityPreset;
    propersMode: PropersMode;
    trashProfileId?: string;
    trashScoreSet?: string;
    upgradeAllowed: boolean;
};
export type FromPresetRequest = {
    preset: QualityPreset;
};
export type UpdateProfileRequest = {
    cutoff: number;
    cutoffFormatScore: number;
    formatScores: FormatScoreRequest[];
    items: ProfileItemRequest[];
    minFormatScore: number;
    minUpgradeFormatScore: number;
    name: string;
    propersMode: PropersMode;
    upgradeAllowed: boolean;
};
export type SchedulesResponse = {
    cutoffSweepDays: number;
    missingSweepDays: number;
    pendingCheckMinutes: number;
    rssIntervalMinutes: number;
};
export type SchedulesRequest = {
    cutoffSweepDays: number;
    missingSweepDays: number;
    rssIntervalMinutes: number;
};
export type SearchOptionsResponse = {
    searchOnAdd: boolean;
};
export type SearchOptionsRequest = {
    searchOnAdd: boolean;
};
export type StartSearchRequest = {
    episodes?: string[];
    interactive: boolean;
    title: string;
};
export type IndexerRunStatus = "PENDING" | "DONE" | "FAILED" | "SKIPPED";
export type SearchIndexerResponse = {
    message: string;
    name: string;
    status: IndexerRunStatus;
};
export type QualityBucketResponse = {
    meetsCutoff: boolean;
    name: string;
    qualityIds: number[];
};
export type SearchProfileResponse = {
    buckets: QualityBucketResponse[];
    cutoff: string;
    id: string;
    name: string;
    penalizedFormats: string[];
};
export type ReleaseFeature = "DOLBY_VISION" | "HDR" | "ATMOS" | "LOSSLESS_AUDIO";
export type RejectionReason = "UNKNOWN_TITLE" | "UNKNOWN_EPISODE" | "UNABLE_TO_PARSE" | "QUALITY_NOT_ALLOWED" | "FORMAT_SCORE_TOO_LOW" | "LANGUAGE_NOT_WANTED" | "UNKNOWN_RUNTIME" | "SIZE_TOO_SMALL" | "SIZE_TOO_LARGE" | "SAMPLE" | "RAW_DISK" | "SPLIT_EPISODE" | "BLOCKLISTED" | "ALREADY_IMPORTED" | "NOT_ENOUGH_SEEDERS" | "INDEXER_BACKOFF" | "UPGRADE_NOT_ALLOWED" | "NOT_AN_UPGRADE" | "REPACK_DIFFERENT_GROUP" | "PROPER_NOT_WANTED" | "SAME_EPISODES_GRABBED" | "ALREADY_QUEUED" | "IN_HISTORY" | "SEASON_NOT_FULLY_AIRED" | "SEASON_NOT_WANTED" | "SEASON_PACK_ONLY" | "NOT_MONITORED" | "SEARCH_MISMATCH" | "NOT_RELEASED" | "DELAYED" | "PENDING" | "NOT_ENOUGH_SPACE" | "BLOCKED_FILE" | "METADATA_TIMEOUT" | "STALLED" | "IMPORT_FAILED" | "DOWNLOAD_FAILED";
export type Rejection = {
    message: string;
    reason: RejectionReason;
    temporary: boolean;
};
export type ReleaseDecision = {
    cfScore: number;
    features: ReleaseFeature[];
    formats: string[];
    freeleech: boolean;
    indexer: string;
    infoHash: string;
    name: string;
    publishedAt: string;
    quality: Quality;
    rank: number;
    rejections: Rejection[];
    release: string;
    seeders: number;
    sizeBytes: number;
};
export type SearchResponse = {
    cancelled: boolean;
    completed: boolean;
    indexers: SearchIndexerResponse[];
    profile: SearchProfileResponse;
    releases: ReleaseDecision[];
    searchId: string;
    startedAt: string;
    title: string;
    trigger: SearchTrigger;
};
export type GrabRequest = {
    "override": boolean;
    releaseId: string;
};
export type GrabStatus = "CHECKING" | "DOWNLOADING" | "REJECTED";
export type GrabResponse = {
    blockedFile?: string;
    download?: string;
    next?: string;
    status: GrabStatus;
};
export type AcquisitionSettingsResponse = {
    defaultDelayMinutes: number;
    defaultProfileId: string;
    settleWindowSeconds: number;
    trashSyncEnabled: boolean;
    upgradesEnabled: boolean;
};
export type AcquisitionSettingsRequest = {
    defaultDelayMinutes: number;
    defaultProfileId: string;
    settleWindowSeconds: number;
    trashSyncEnabled: boolean;
    upgradesEnabled?: boolean;
};
export type TrashApp = "RADARR" | "SONARR";
export type TrashProfileResponse = {
    app: TrashApp;
    cutoff: string;
    formatCount: number;
    name: string;
    qualities: string[];
    scoreSet: string;
    syncedAt: string;
    trashId: string;
};
export type TrashStatusResponse = {
    enabled: boolean;
    lastAttemptAt?: string;
    lastError?: string;
    lastSyncedAt?: string;
};
export type AttentionItemResponse = {
    action: string;
    cause: string;
    dismissible: boolean;
    id: string;
    jobId: string | null;
    kind: string;
    mutable: boolean;
    openedAt: string;
    ref: string;
    resolvedAt: string | null;
    scope: string;
    subject: string;
    text: string;
    tier: string;
    titleId: string | null;
};
export type SnoozeLength = "DAY" | "WEEK";
export type SnoozeAttentionRequest = {
    length: SnoozeLength;
};
export type Severity = "INFO" | "WARN" | "ERROR";
export type HistoryCategory = "NEEDS_YOU" | "GRABS_IMPORTS" | "REQUESTS_ISSUES" | "SUBTITLES" | "SYSTEM" | "TRANSCODES";
export type HistoryEntryResponse = {
    at: string;
    detail: string;
    episodes: string[];
    eventId: string;
    milestone: boolean;
    severity: Severity;
    text: string;
    titleId: string | null;
    titleName: string;
    topic: string;
    topicName: string;
    "type": string;
};
export type KindScope = "REQUESTER" | "ADMIN";
export type NotificationKindResponse = {
    "default": boolean;
    kind: string;
    label: string;
    optIn: boolean;
    scope: KindScope;
};
export type NotificationUrlResponse = {
    createdAt: string;
    id: string;
    kinds: string[];
    label: string;
    lastError: string;
    lastSentAt: string | null;
    maskedUrl: string;
};
export type NotificationUrlRequest = {
    kinds?: string[] | null;
    label?: string;
    url: string;
};
export type NotificationUrlChangeRequest = {
    kinds?: string[];
    label?: string;
};
export type NotificationResponse = {
    body: string;
    createdAt: string;
    id: string;
    kind: string;
    link: string;
    read: boolean;
    resolvedAt: string | null;
    title: string;
};
export type NotificationListResponse = {
    notifications: NotificationResponse[];
    unreadCount: number;
};
export type PipelineStage = "REQUESTED" | "SEARCHING" | "DOWNLOADING" | "IMPORTING" | "AVAILABLE";
export type PipelineStepState = "NONE" | "QUEUED" | "RUNNING" | "DONE" | "FAILED" | "SKIPPED";
export type PipelineStepResponse = {
    agentId: string | null;
    at: string | null;
    jobId: string | null;
    percent: number | null;
    phase: string;
    reason: string;
    release: string;
    secondsLeft: number | null;
    speedBps: number | null;
    state: PipelineStepState;
};
export type PipelineStepsResponse = {
    download: PipelineStepResponse;
    "import": PipelineStepResponse;
    subtitles: PipelineStepResponse;
    transcode: PipelineStepResponse;
};
export type SubsChipResponse = {
    missing: string[];
    satisfied: string[];
    state: string;
};
export type PipelineRowResponse = {
    detail: string;
    downloadId: string | null;
    episodeId: string | null;
    failed: boolean;
    "number": number;
    requestId: string | null;
    season: number;
    stage: PipelineStage;
    steps: PipelineStepsResponse;
    subs?: SubsChipResponse;
    titleId: string;
    updatedAt: string;
    wanted: boolean;
};
export type TimelineEntryResponse = {
    at: string;
    detail: string;
    episodes: string[];
    eventId: string;
    milestone: boolean;
    severity: Severity;
    text: string;
    "type": string;
};
export type AttributionResponse = {
    link: string;
    logoUrl: string;
    notice: string;
};
export type MediaKind = "MOVIE" | "SERIES";
export type DiscoverItemResponse = {
    inLibrary: boolean;
    kind: MediaKind;
    name: string;
    overview: string;
    posterUrl: string | null;
    titleId: string | null;
    tmdbId: number;
    year: number;
};
export type DiscoverResponse = {
    items: DiscoverItemResponse[];
    trending: boolean;
};
export type DiscoverSeasonResponse = {
    episodeCount: number;
    monitored: boolean;
    "number": number;
};
export type DiscoverDetailResponse = {
    inLibrary: boolean;
    kind: MediaKind;
    name: string;
    overview: string;
    posterUrl: string | null;
    seasons: DiscoverSeasonResponse[];
    titleId: string | null;
    tmdbId: number;
    year: number;
};
export type LanguageOptionResponse = {
    code: string;
    name: string;
};
export type WantedLanguageEntry = {
    forced: boolean;
    hearingImpaired: boolean;
    language: string;
};
export type WantedLanguagesResponse = {
    available: LanguageOptionResponse[];
    languages: WantedLanguageEntry[];
};
export type UpdateWantedLanguagesRequest = {
    languages: WantedLanguageEntry[];
};
export type ScanCandidateResponse = {
    kind: MediaKind;
    name: string;
    overview: string;
    posterUrl: string | null;
    score: number;
    tmdbId: number;
    year: number;
};
export type ScanReviewState = "PENDING" | "MATCHED" | "IGNORED";
export type ScanReviewResponse = {
    candidates: ScanCandidateResponse[];
    createdAt: string;
    folderPath: string;
    id: string;
    kind: MediaKind;
    parsedTitle: string;
    parsedYear: number | null;
    state: ScanReviewState;
    titleId: string | null;
    tmdbHint: number | null;
};
export type MatchScanReviewRequest = {
    tmdbId: number;
};
export type CatalogSettingsResponse = {
    language: string;
    releaseRegion: string;
};
export type UpdateCatalogSettingsRequest = {
    language: string;
    releaseRegion: string;
};
export type TitleSort = "NAME" | "ADDED" | "YEAR" | "NEXT_AIRING";
export type TitleImagesResponse = {
    backdrop: string | null;
    logo: string | null;
    poster: string | null;
};
export type NextEpisodeResponse = {
    airDate: string;
    "number": number;
    season: number;
};
export type ReleaseDatesResponse = {
    digital: string | null;
    physical: string | null;
    theatrical: string | null;
};
export type EpisodeResponse = {
    airDate: string | null;
    airedNumber: number;
    airedSeason: number;
    id: string;
    monitored: boolean;
    name: string;
    "number": number;
    released: boolean;
    runtimeMinutes: number;
    season: number;
};
export type SeasonResponse = {
    episodes: EpisodeResponse[];
    monitored: boolean;
    "number": number;
};
export type TitleResponse = {
    addedAt: string;
    allowUpgrades: boolean;
    episodeGroupId: string;
    id: string;
    images: TitleImagesResponse;
    imdbId: string | null;
    kind: MediaKind;
    languagesOverride: WantedLanguageEntry[] | null;
    monitorFutureSeasons: boolean;
    monitored: boolean;
    name: string;
    nextEpisode?: NextEpisodeResponse;
    origin: string;
    originalLanguage: string;
    originalName: string;
    overview: string;
    profileId: string;
    releaseDates: ReleaseDatesResponse;
    released: boolean;
    releasedAt: string | null;
    requestedBy: string | null;
    runtimeMinutes: number;
    seasonCount: number;
    seasons: SeasonResponse[];
    seriesStatus: string;
    tmdbId: number;
    tvdbId: string | null;
    wantedEpisodeCount: number;
    year: number;
};
export type StorageScope = {
    seasons?: number[];
    titleId: string;
    wholeSeries?: boolean;
};
export type SetScopeMonitoredRequest = {
    monitored?: boolean;
    scope: StorageScope;
};
export type RemoveTitleResponse = {
    id: string;
};
export type UpdateTitleRequest = {
    allowUpgrades?: boolean;
    monitorFutureSeasons?: boolean;
    monitored?: boolean;
    profileId?: string;
};
export type SelectEpisodeGroupRequest = {
    groupId?: string;
};
export type EpisodeGroupType = "ORIGINAL_AIR_DATE" | "ABSOLUTE" | "DVD" | "DIGITAL" | "STORY_ARC" | "PRODUCTION" | "TV" | "UNKNOWN";
export type EpisodeGroupResponse = {
    episodeCount: number;
    groupCount: number;
    id: string;
    name: string;
    "type": EpisodeGroupType;
};
export type UpdateEpisodeRequest = {
    monitored?: boolean;
};
export type UpdateTitleLanguagesRequest = {
    languages: WantedLanguageEntry[] | null;
};
export type RefreshTitleResponse = {
    queued: boolean;
};
export type UpdateSeasonRequest = {
    monitored?: boolean;
};
export type ApiKeyResponse = {
    createdAt: string;
    id: string;
    name: string;
    owner: string;
};
export type CreateApiKeyRequest = {
    name: string;
};
export type CreatedApiKeyResponse = {
    createdAt: string;
    id: string;
    key: string;
    name: string;
    owner: string;
};
export type Permissions = {
    autoApproveMovies: boolean;
    autoApproveTv: boolean;
    manageFiles: boolean;
    reportIssues: boolean;
    viewOthersRequests: boolean;
};
export type UserDefaultsRequest = {
    autoApproveMovies: boolean;
    autoApproveTv: boolean;
    manageFiles: boolean;
    reportIssues: boolean;
    viewOthersRequests: boolean;
};
export type MergeLocalAdminRequest = {
    /** Magpie ID of the Jellyfin user */
    jellyfinUser: string;
};
export type Role = "ADMIN" | "REQUESTER";
export type MeResponse = {
    displayName: string;
    id: string;
    jellyfin: boolean;
    localAdmin: boolean;
    onlyOwnTitles: boolean;
    permissions: Permissions;
    role: Role;
    setupInProgress: boolean;
    username: string;
};
export type ChangePasswordRequest = {
    currentPassword: string;
    newPassword: string;
};
export type PasswordChangedResponse = {
    changed: boolean;
};
export type CredentialsRequest = {
    password: string;
    username: string;
};
export type SignInMethodsResponse = {
    jellyfin: boolean;
    jellyfinReachable: boolean;
    quickConnect: boolean;
};
export type QuickConnectStartResponse = {
    code: string;
    expiresAt: string;
    handle: string;
};
export type QuickConnectStatus = "PENDING" | "APPROVED";
export type QuickConnectPollResponse = {
    status: QuickConnectStatus;
    user?: MeResponse;
};
export type SignedOutResponse = {
    signedOut: boolean;
};
export type PreferencesRequest = {
    onlyOwnTitles: boolean;
};
export type StepOutcome = "PENDING" | "DONE" | "SKIPPED";
export type SetupStep = "LOCAL_ADMIN" | "TMDB" | "QBITTORRENT" | "PROWLARR" | "JELLYFIN" | "LIBRARY_FOLDERS" | "QUALITY_PRESET" | "WANTED_LANGUAGES" | "OPENSUBTITLES" | "ARR_IMPORT";
export type SetupStepResponse = {
    outcome: StepOutcome;
    required: boolean;
    step: SetupStep;
};
export type SetupProgressResponse = {
    active: boolean;
    steps: SetupStepResponse[];
};
export type SetupStepRequest = {
    outcome: StepOutcome;
};
export type SignInSettings = {
    allowJellyfin: boolean;
};
export type UserResponse = {
    createdAt: string;
    disabled: boolean;
    displayName: string;
    id: string;
    lastLoginAt?: string;
    localAdmin: boolean;
    permissions: Permissions;
    role: Role;
    source: string;
    username: string;
};
export type UpdateUserRequest = {
    autoApproveMovies?: boolean;
    autoApproveTv?: boolean;
    disabled?: boolean;
    manageFiles?: boolean;
    reportIssues?: boolean;
    role?: Role;
    viewOthersRequests?: boolean;
};
export type CoverageSort = "MISSING";
export type TitleCoverageResponse = {
    episodesAvailable: number;
    episodesWanted: number;
    episodesWithFile: number;
    sizeBytes: number;
    title: string;
};
export type EpisodeRefResponse = {
    episode: string;
    "number": number;
    season: number;
};
export type HdrFormat = "NONE" | "HDR10" | "HDR10_PLUS" | "DOLBY_VISION" | "HLG";
export type StreamKind = "VIDEO" | "AUDIO" | "SUBTITLE";
export type StreamResponse = {
    bitDepth: number;
    bitrateKbps: number;
    channels: number;
    codec: string;
    "default": boolean;
    forced: boolean;
    image: boolean;
    index: number;
    kind: StreamKind;
    language: string;
};
export type MediaInfoResponse = {
    bitrateKbps: number;
    container: string;
    durationSeconds: number;
    hdr: HdrFormat;
    height: number;
    streams: StreamResponse[];
    width: number;
};
export type MediaFileResponse = {
    available: boolean;
    download?: string;
    episodes: EpisodeRefResponse[];
    id: string;
    importedAt: string;
    mediaInfo: MediaInfoResponse;
    origin: string;
    path: string;
    quality: Quality;
    releaseName: string;
    renameProblem?: string;
    rootFolder: string;
    size: number;
    title: string;
    transcoded: boolean;
};
export type LinkMode = "HARDLINK" | "COPY" | "UNKNOWN";
export type RootFolderResponse = {
    id: string;
    kind: MediaKind;
    link: LinkMode;
    path: string;
    reviewCount: number;
    titleCount: number;
};
export type HardlinkCheckResponse = {
    downloadPath: string;
    problem?: string;
    rootFolders: RootFolderResponse[];
};
export type ImportStatus = "PENDING" | "IMPORTED" | "FAILED" | "MANUAL" | "REMOVED";
export type ImportEpisodeResponse = {
    id: string;
    name: string;
    "number": number;
    season: number;
};
export type FileKind = "VIDEO" | "SUBTITLE" | "IGNORED";
export type ImportFileResponse = {
    episodes: EpisodeRefResponse[];
    kind: FileKind;
    path: string;
    sample: boolean;
    size: number;
};
export type ImportResponse = {
    attempts: number;
    download: string;
    episodes: ImportEpisodeResponse[];
    files: ImportFileResponse[];
    kind: MediaKind;
    reason: string;
    releaseName: string;
    status: ImportStatus;
    title: string;
    titleName: string;
    updatedAt: string;
};
export type FileMappingRequest = {
    episodes: string[];
    path: string;
};
export type ManualImportRequest = {
    files: FileMappingRequest[];
};
export type AddRootFolderRequest = {
    kind: MediaKind;
    path: string;
};
export type LibraryScanResponse = {
    error: string;
    finishedAt: string | null;
    found: number;
    ignored: number;
    linked: number;
    renameMatched: boolean;
    reported: number;
    running: boolean;
    startedAt: string | null;
};
export type ScanOptionsRequest = {
    renameMatched: boolean;
};
export type StorageDiskResponse = {
    error: string;
    freeBytes: number;
    magpieBytes: number;
    paths: string[];
    totalBytes: number;
};
export type WatchSyncResponse = {
    error: string;
    matchedPaths: number;
    playedPaths: number;
    running: boolean;
    startedAt: string | null;
    syncedAt: string | null;
    trusted: boolean;
};
export type StorageThresholdsResponse = {
    finishedSeasonDays: number;
    largeGbPerHour: number;
    neverWatchedDays: number;
    staleDays: number;
};
export type SuggestionReason = "NEVER_WATCHED" | "STALE" | "FINISHED_SEASON" | "LARGE";
export type WatchResponse = {
    lastPlayedAt: string | null;
    plays: number;
    started: boolean;
    viewers: number;
};
export type StorageGroupResponse = {
    durationSeconds: number;
    episodes: number;
    episodesWatched: number;
    files: string[];
    importedAt: string;
    kept: boolean;
    monitored: boolean;
    reasons: SuggestionReason[];
    season: number | null;
    sizeBytes: number;
    watch: WatchResponse;
};
export type StorageTitleResponse = {
    kind: MediaKind;
    name: string;
    seasons: StorageGroupResponse[];
    title: string;
    totals: StorageGroupResponse;
    year: number;
};
export type StorageResponse = {
    disks: StorageDiskResponse[];
    sync: WatchSyncResponse;
    thresholds: StorageThresholdsResponse;
    titles: StorageTitleResponse[];
};
export type DeleteFilesRequest = {
    files: string[];
};
export type StorageKeepRequest = {
    kept: boolean;
    scope: StorageScope;
};
export type StorageThresholdsRequest = {
    finishedSeasonDays: number;
    largeGbPerHour: number;
    neverWatchedDays: number;
    staleDays: number;
};
export type AboutResponse = {
    buildDate?: string;
    version: string;
};
export type BackupKind = "DAILY" | "PRE_MIGRATION" | "PRE_RESTORE" | "MANUAL";
export type BackupResponse = {
    createdAt: string;
    kind: BackupKind;
    name: string;
    size: number;
};
export type RestoreResponse = {
    restarting: boolean;
};
export type ExternalService = "TMDB" | "QBITTORRENT" | "PROWLARR" | "JELLYFIN" | "OPENSUBTITLES";
export type HealthStatus = "UNKNOWN" | "HEALTHY" | "UNHEALTHY" | "NOT_CONFIGURED";
export type ServiceHealthResponse = {
    checkedAt?: string;
    detail: string;
    error: string;
    service: ExternalService;
    status: HealthStatus;
    version: string;
};
export type JellyfinConnection = {
    apiKey: string;
    url: string;
};
export type OpenSubtitlesConnection = {
    password: string;
    username: string;
};
export type ProwlarrConnection = {
    apiKey: string;
    url: string;
};
export type QBittorrentConnection = {
    apiKey: string;
    category: string;
    localPath?: string;
    remotePath?: string;
    url: string;
};
export type TmdbConnection = {
    apiKey: string;
};
export type ConnectionsResponse = {
    health: ServiceHealthResponse[];
    jellyfin: JellyfinConnection;
    openSubtitles: OpenSubtitlesConnection;
    prowlarr: ProwlarrConnection;
    qbittorrent: QBittorrentConnection;
    tmdb: TmdbConnection;
};
export type UpdateConnectionsRequest = {
    jellyfin?: JellyfinConnection;
    openSubtitles?: OpenSubtitlesConnection;
    prowlarr?: ProwlarrConnection;
    qbittorrent?: QBittorrentConnection;
    tmdb?: TmdbConnection;
};
export type ProbeConnectionRequest = {
    jellyfin?: JellyfinConnection;
    openSubtitles?: OpenSubtitlesConnection;
    prowlarr?: ProwlarrConnection;
    qbittorrent?: QBittorrentConnection;
    tmdb?: TmdbConnection;
};
export type MigrationOptions = {
    importAliases: boolean;
    renameFolders: boolean;
};
export type PathAccess = "OK" | "MISSING" | "NOT_A_FOLDER" | "NOT_WRITABLE" | "NOT_ABSOLUTE";
export type App = "SONARR" | "RADARR";
export type MigrationPath = {
    access: PathAccess;
    app: App;
    "from": string;
    to: string;
};
export type Phase = "SETUP" | "DRY_RUN_RUNNING" | "DRY_RUN_FAILED" | "REVIEW" | "COMMIT_RUNNING" | "COMMIT_FAILED" | "DONE";
export type MigrationProgress = {
    done: number;
    step: string;
    total: number;
};
export type MigrationAppReport = {
    app: App;
    matched: number;
    review: number;
    skipped: number;
};
export type MigrationReport = {
    apps: MigrationAppReport[];
    blocklistWithHash: number;
    blocklistWithoutHash: number;
    files: number;
    formatClashes: number;
    formats: number;
    history: number;
    missingFiles: number;
    numberingMismatches: number;
    profileClashes: number;
    profiles: number;
    releaseProfileFormats: number;
    unmappedEpisodes: number;
    untranslatedSpecs: number;
    warnings: string[];
};
export type ClashChoice = "PENDING" | "SONARR" | "RADARR" | "KEEP_BOTH";
export type ClashKind = "FORMAT" | "PROFILE";
export type MigrationClash = {
    choice: ClashChoice;
    id: string;
    kind: ClashKind;
    name: string;
    radarr: string[];
    sonarr: string[];
};
export type NumberingDecision = "PENDING" | "GROUP" | "AIRED";
export type MigrationGroupOption = {
    id: string;
    name: string;
    score: number;
    "type": number;
};
export type MigrationSeasonCount = {
    episodes: number;
    season: number;
};
export type MigrationNumberingReview = {
    decision: NumberingDecision;
    group: string;
    groups: MigrationGroupOption[];
    id: string;
    name: string;
    sonarrSeasons: MigrationSeasonCount[];
    suggested: string;
    tmdbSeasons: MigrationSeasonCount[];
};
export type ReviewQueue = "TITLES" | "NUMBERING" | "CLASHES" | "SPECS" | "SERIES_TYPES";
export type MigrationQueueCount = {
    pending: number;
    queue: ReviewQueue;
    total: number;
};
export type SeriesTypeDecision = "PENDING" | "IMPORT" | "SKIP";
export type MigrationSeriesTypeReview = {
    decision: SeriesTypeDecision;
    id: string;
    name: string;
    "type": string;
};
export type SpecDecision = "PENDING" | "DROP" | "EDIT";
export type MigrationSpecReview = {
    app: App;
    decision: SpecDecision;
    formatName: string;
    id: string;
    kind: string;
    options: string[];
    rawValue: string;
    reason: string;
    specName: string;
    value: string;
};
export type MigrationCandidate = {
    kind: MediaKind;
    name: string;
    tmdb: number;
    year: number;
};
export type TitleDecision = "PENDING" | "MATCH" | "SPLIT" | "SKIP";
export type MigrationTitleReview = {
    app: App;
    candidates: MigrationCandidate[];
    decision: TitleDecision;
    id: string;
    kind: MediaKind;
    name: string;
    tmdb: number[];
    year: number;
};
export type MigrationReviews = {
    clashes: MigrationClash[];
    numbering: MigrationNumberingReview[];
    queues: MigrationQueueCount[];
    seriesTypes: MigrationSeriesTypeReview[];
    specs: MigrationSpecReview[];
    titles: MigrationTitleReview[];
};
export type MigrationSource = {
    app: App;
    rootFolders: string[];
    skipped: boolean;
    url: string;
    version: string;
};
export type CommitStep = "CUSTOM_FORMATS" | "QUALITY_PROFILES" | "DELAY_PROFILES" | "TITLES" | "ROOT_FOLDERS" | "MEDIA_FILES" | "BLOCKLIST" | "HISTORY";
export type MigrationSummaryStep = {
    imported: number;
    step: CommitStep;
};
export type MigrationSummary = {
    missingFiles: string[];
    skippedTitles: string[];
    steps: MigrationSummaryStep[];
    unmappedFiles: string[];
};
export type MigrationResponse = {
    canCommit: boolean;
    cutoverConfirmed: boolean;
    error: string;
    failedStep: string;
    options: MigrationOptions;
    paths: MigrationPath[];
    phase: Phase;
    progress: MigrationProgress;
    report?: MigrationReport;
    reviews?: MigrationReviews;
    sources: MigrationSource[];
    summary?: MigrationSummary;
};
export type MigrationConnectRequest = {
    apiKey?: string;
    app: App;
    skip?: boolean;
    url?: string;
};
export type MigrationCutoverRequest = {
    confirmed?: boolean;
};
export type MigrationOptionsRequest = {
    importAliases?: boolean;
    renameFolders?: boolean;
};
export type MigrationPathRequest = {
    app: App;
    "from": string;
    to?: string;
};
export type MigrationPathsRequest = {
    paths: MigrationPathRequest[];
};
export type MigrationPathCheckRequest = {
    path?: string;
};
export type MigrationPathCheck = {
    access: PathAccess;
    path: string;
};
export type MigrationDecisionRequest = {
    clash?: ClashChoice;
    group?: string;
    id: string;
    numbering?: NumberingDecision;
    queue: ReviewQueue;
    seriesType?: SeriesTypeDecision;
    spec?: SpecDecision;
    title?: TitleDecision;
    tmdb?: number[];
    value?: string;
};
export type MigrationSkipQueueRequest = {
    queue: ReviewQueue;
};
export type RequestStatus = "PENDING" | "APPROVED" | "PROCESSING" | "PARTIALLY_AVAILABLE" | "AVAILABLE" | "DECLINED" | "FAILED";
export type StatusCountResponse = {
    count: number;
    status: RequestStatus;
};
export type RequesterResponse = {
    displayName: string;
    id: string;
};
export type RequestResponse = {
    availableItems: number;
    createdAt: string;
    decidedAt: string | null;
    decidedBy: string | null;
    declineReason: string;
    failureReason: string;
    id: string;
    kind: MediaKind;
    profileId: string;
    requester: RequesterResponse;
    scope: string;
    seasons: number[];
    status: RequestStatus;
    titleId: string | null;
    tmdbId: number;
    totalItems: number;
};
export type RequestListResponse = {
    counts: StatusCountResponse[];
    items: RequestResponse[];
    total: number;
};
export type CreateRequestRequest = {
    kind: MediaKind;
    scope: string;
    seasons?: number[];
    tmdbId: number;
};
export type IssueEpisodeResponse = {
    id: string;
    name: string;
    "number": number;
    season: number;
};
export type IssueResponse = {
    action: string;
    comments: number;
    createdAt: string;
    episode?: IssueEpisodeResponse;
    episodeId: string | null;
    id: string;
    kind: string;
    reporter: RequesterResponse;
    resolvedAt: string | null;
    resolvedBy: string;
    status: string;
    text: string;
    titleId: string;
    titleName: string;
};
export type IssueListResponse = {
    items: IssueResponse[];
    total: number;
};
export type ReportIssueRequest = {
    episodeId?: string;
    kind: string;
    text: string;
    titleId: string;
};
export type IssueCommentResponse = {
    author: RequesterResponse;
    body: string;
    createdAt: string;
    id: string;
};
export type IssueThreadResponse = {
    comments: IssueCommentResponse[];
    issue: IssueResponse;
};
export type IssueActionRequest = {
    action: string;
    waitingRemoved?: boolean;
};
export type CommentIssueRequest = {
    body: string;
};
export type MyLibraryResponse = {
    titleIds: string[];
};
export type TitleOwnersResponse = {
    owners: RequesterResponse[];
};
export type SeasonStateResponse = {
    monitored: boolean;
    "number": number;
    requested: boolean;
};
export type TitleSeasonsResponse = {
    seasons: SeasonStateResponse[];
};
export type ApproveRequestRequest = {
    profileId?: string;
};
export type DeclineRequestRequest = {
    reason?: string;
};
export type MissingReason = "NO_MATCH" | "QUOTA_EXHAUSTED" | "WHISPER_FAILED" | "NOT_ORIGINAL_LANGUAGE";
export type SubtitleSource = "EMBEDDED" | "RELEASE" | "PROVIDER" | "WHISPER";
export type CoverageStatus = "SATISFIED" | "PENDING" | "MISSING";
export type CoverageResponse = {
    forced: boolean;
    language: string;
    nextAttemptAt?: string;
    reason?: MissingReason;
    source?: SubtitleSource;
    status: CoverageStatus;
    waitingForQuota: boolean;
    waitingForWhisper: boolean;
};
export type SubtitleResponse = {
    addedAt: string;
    forced: boolean;
    id: string;
    language: string;
    path: string;
    releaseName: string;
    score?: number;
    sdh: boolean;
    source: SubtitleSource;
    syncOffsetMs?: number;
    synced: boolean;
    upgradeUntil?: string;
};
export type FileSubtitlesResponse = {
    coverage: CoverageResponse[];
    mediaFile: string;
    subtitles: SubtitleResponse[];
};
export type CandidateResponse = {
    acceptable: boolean;
    aiTranslated: boolean;
    fileId: number;
    forced: boolean;
    hashMatch: boolean;
    hearingImpaired: boolean;
    language: string;
    maxPoints: number;
    points: number;
    releaseName: string;
    score: number;
};
export type DownloadSubtitleRequest = {
    fileId: number;
    forced: boolean;
    language: string;
};
export type QuotaResponse = {
    pausedUntil: string | null;
    problem: string;
    remaining: number | null;
    resetAt: string | null;
    vip: boolean;
};
export type WhisperModel = "large-v3-turbo" | "large-v3" | "medium" | "small" | "parakeet";
export type SubtitleSettingsBody = {
    autoSync: boolean;
    minScoreEpisode: number;
    minScoreMovie: number;
    upgradeCheckHours: number;
    upgradeWindowDays: number;
    whisperEnabled: boolean;
    whisperModel: WhisperModel;
};
export type AgentCapabilityResponse = {
    capability: string;
    error: string;
    ok: boolean;
    testedAt: string;
};
export type AgentDeviceResponse = {
    capabilities: AgentCapabilityResponse[];
    driver: string;
    healthy: boolean;
    id: string;
    maxSessions: number;
    name: string;
    slots: number;
    vendor: string;
};
export type TransferMode = "DOWNLOAD_FIRST" | "DIRECT_READ";
export type AgentResponse = {
    devices: AgentDeviceResponse[];
    draining: boolean;
    ffmpegVersion: string;
    hostname: string;
    id: string;
    lastSeenAt: string;
    lifetimeSavedBytes: number;
    mode: TransferMode;
    online: boolean;
    scratchFreeBytes: number;
    slotsOverride: number | null;
    throughputBps: number;
    usableSlots: number;
    version: string;
};
export type UpdateAgentRequest = {
    draining: boolean;
    mode: TransferMode;
    slotsOverride: number | null;
};
export type RetestResponse = {
    agent: string;
};
export type BacklogResponse = {
    backlog: number;
    eligible: number;
    skipped: {
        [key: string]: number;
    };
};
export type ExclusionScope = "TITLE" | "ROOT_FOLDER";
export type ExclusionResponse = {
    ref: string;
    scope: ExclusionScope;
};
export type JobState = "QUEUED" | "OFFERED" | "LEASED" | "FETCHING" | "ENCODING" | "CHECKING" | "UPLOADING" | "VERIFYING" | "VERIFIED" | "SWAPPED" | "COMPLETED" | "FAILED" | "NOT_WORTH_IT" | "CANCELLED";
export type JobKind = "TRANSCODE" | "WHISPER";
export type TargetCodec = "HEVC_10" | "AV1_10";
export type JobResponse = {
    agent: string | null;
    agentName: string;
    attempt: number;
    episodes: string;
    error: string;
    fileName: string;
    finishedAt: string | null;
    id: string;
    kind: JobKind;
    language: string;
    maxAttempts: number;
    mediaFile: string;
    notBefore: string | null;
    origin: string;
    prefetched: boolean;
    progress: number;
    queuedAt: string;
    state: JobState;
    targetCodec?: TargetCodec;
    title: string;
    titleName: string;
};
export type JobListResponse = {
    backlog: number;
    counts: {
        [key: string]: number;
    };
    jobs: JobResponse[];
    skipped: {
        [key: string]: number;
    };
    total: number;
};
export type AgentSecretResponse = {
    configured: boolean;
    masked: string;
    secret: string;
};
export type EncoderCalibrationResponse = {
    encoder: string;
    max: number;
    min: number;
    presets: {
        [key: string]: number;
    };
    qualityArg: string;
};
export type TranscodePreset = "ARCHIVE" | "HIGH" | "BALANCED" | "SMALL";
export type TranscodeSettingsResponse = {
    bitrateCapsMbps: {
        [key: string]: number;
    };
    defaultSlotsPerGpu: number;
    enabled: boolean;
    encoderOverrides: {
        [key: string]: number;
    };
    encoders: EncoderCalibrationResponse[];
    lowBitratePct: number;
    minSavingPct: number;
    preset: TranscodePreset;
    skipAlreadyTarget: boolean;
    skipLowBitrate: boolean;
    targetCodec: TargetCodec;
    transferCap: number;
};
export type UpdateTranscodeSettingsRequest = {
    bitrateCapsMbps: {
        [key: string]: number;
    };
    defaultSlotsPerGpu: number;
    enabled: boolean;
    encoderOverrides: {
        [key: string]: number;
    };
    lowBitratePct: number;
    minSavingPct: number;
    preset: TranscodePreset;
    skipAlreadyTarget: boolean;
    skipLowBitrate: boolean;
    targetCodec: TargetCodec;
    transferCap: number;
};
export type AgentOffline = {
    agent: string;
    since: string;
};
export type AgentOnline = {
    agent: string;
    hostname: string;
};
export type AttentionChanged = {
    count: number;
    item: string;
    kind: string;
    open: boolean;
    ref: string;
};
export type CoverageSettled = {
    mediaFile: string;
    missing: string[];
    satisfied: string[];
    title: string;
};
export type CutoffMet = {
    cfScore: number;
    episodes: string[];
    file: string;
    origin: string;
    quality: Quality;
    title: string;
};
export type DeleteReason = "UPGRADED" | "REMOVED" | "TITLE_REMOVED" | "ROOT_FOLDER_REMOVED";
export type DownloadFile = {
    path: string;
    size: number;
};
export type DownloadCompleted = {
    cfScore: number;
    contentPath: string;
    download: string;
    episodes: string[];
    files: DownloadFile[];
    infoHash: string;
    quality: Quality;
    releaseName: string;
    seedingMode: SeedingMode;
    title: string;
};
export type DownloadFailed = {
    download: string;
    reason: string;
    title: string;
};
export type DownloadProgressed = {
    download: string;
    eta: number;
    progress: number;
    ratio: number;
    sizeBytes: number;
    speedBps: number;
    state: DownloadState;
    torrent: string;
    uploadBps: number;
};
export type DownloadRemoved = {
    download: string;
    title: string;
};
export type EpisodeMove = {
    episode: string;
    fromNo: number;
    fromSeason: number;
    toNo: number;
    toSeason: number;
};
export type EpisodeGroupChanged = {
    groupId: string;
    moves: EpisodeMove[];
    title: string;
};
export type EpisodeRef = {
    episode: string;
    "number": number;
    season: number;
};
export type EpisodesAnnounced = {
    episodes: EpisodeRef[];
    title: string;
};
export type ExternalIDs = {
    imdb?: string;
    tmdb: number;
    tvdb?: string;
};
export type FileDeleted = {
    episodes: EpisodeRef[];
    mediaFile: string;
    path: string;
    reason: DeleteReason;
    title: string;
};
export type Stream = {
    bitDepth: number;
    bitrateKbps: number;
    channels: number;
    codec: string;
    "default": boolean;
    forced: boolean;
    image: boolean;
    index: number;
    kind: StreamKind;
    language: string;
    startTime: number;
};
export type MediaInfo = {
    bitrateKbps: number;
    container: string;
    duration: number;
    hdr: HdrFormat;
    height: number;
    streams: Stream[];
    width: number;
};
export type Sidecar = {
    forced: boolean;
    language: string;
    path: string;
    sdh: boolean;
};
export type FileImported = {
    download: string | null;
    episodes: EpisodeRef[];
    mediaFile: string;
    mediaInfo: MediaInfo;
    origin: string;
    osHash: string;
    path: string;
    quality: Quality;
    releaseName: string;
    replaces: string | null;
    sidecars: Sidecar[];
    size: number;
    title: string;
};
export type FileTranscoded = {
    mediaFile: string;
    newSize: number;
    oldSize: number;
    path: string;
};
export type FolderFound = {
    kind: MediaKind;
    parsedTitle: string;
    path: string;
    tmdbHint: number | null;
    year: number | null;
};
export type ImportFailed = {
    download: string;
    manual: boolean;
    reason: string;
    retryable: boolean;
};
export type ImportRemoved = {
    download: string;
    releaseName: string;
    title: string;
};
export type IssueActionRequested = {
    action: string;
    episode: string | null;
    issue: string;
    removedDownloads: string[];
    title: string;
};
export type IssueCommented = {
    author: string;
    issue: string;
    reporter: string;
};
export type IssueReported = {
    episode: string | null;
    issue: string;
    kind: string;
    title: string;
    user: string;
};
export type IssueResolved = {
    by: string;
    issue: string;
    reporter: string;
};
export type ItemAvailable = {
    episodes: string[];
    jellyfinItem: string;
    title: string;
};
export type JobCancelled = {
    job: string;
    mediaFile: string;
    reason: string;
};
export type JobFailed = {
    final: boolean;
    job: string;
    kind: JobKind;
    language: string;
    mediaFile: string;
    reason: string;
};
export type JobProgressed = {
    eta: number;
    job: string;
    mediaFile: string;
    prefetched: boolean;
    progress: number;
    speed: number;
    stage: JobState;
};
export type JobQueued = {
    job: string;
    kind: JobKind;
    mediaFile: string;
    origin: string;
    title: string;
};
export type JobStarted = {
    agent: string;
    attempt: number;
    job: string;
    kind: JobKind;
    mediaFile: string;
};
export type WantedLanguage = {
    forced: boolean;
    hearingImpaired: boolean;
    language: string;
};
export type LanguagesChanged = {
    languages: WantedLanguage[];
    title: string | null;
};
export type ReleaseGrabbed = {
    cfScore: number;
    download: string;
    episodes: string[];
    indexer: string;
    infoHash: string;
    "override": boolean;
    quality: Quality;
    release: string;
    title: string;
    trigger: SearchTrigger;
};
export type ReleaseRejected = {
    blockedFile: string | null;
    download: string | null;
    indexer: string;
    infoHash: string;
    next: string | null;
    reason: RejectionReason;
    release: string;
    title: string;
};
export type SearchOutcome = "GRABBED" | "NOTHING_ACCEPTED" | "NO_RELEASES" | "PENDING_DELAY" | "RELEASES_FOUND";
export type SearchCompleted = {
    accepted: number;
    failedIndexers: string[];
    grabbed: string | null;
    outcome: SearchOutcome;
    search: string;
    title: string;
    total: number;
};
export type SearchResultsReceived = {
    indexer: string;
    message: string;
    releases: ReleaseDecision[];
    search: string;
    status: IndexerRunStatus;
    title: string;
};
export type SearchStarted = {
    episodes: string[];
    indexers: string[];
    interactive: boolean;
    search: string;
    title: string;
    trigger: SearchTrigger;
};
export type NotificationCreated = {
    kind: string;
    link: string;
    notification: string;
    title: string;
    user: string;
};
export type ProjectionUpdated = {
    projection: string;
    title: string | null;
};
export type MonitoringChanged = {
    added: string[];
    movie: boolean | null;
    removed: string[];
    requestId: string | null;
    title: string;
};
export type ProfileChanged = {
    "from": string;
    title: string;
    to: string;
};
export type ScanFolderMatched = {
    folder: string;
    title: string;
};
export type TitleAdded = {
    external: ExternalIDs;
    kind: MediaKind;
    monitored: string[];
    origin: string;
    profile: string;
    released: boolean;
    requestId: string | null;
    requestedBy: string | null;
    scanFolder: string;
    title: string;
};
export type TitleRemoved = {
    deleteFiles: boolean;
    title: string;
};
export type WantedReleased = {
    episodes: string[];
    title: string;
};
export type MigrationProgressed = {
    done: number;
    phase: string;
    step: string;
    total: number;
};
export type ServiceHealthChanged = {
    error: string;
    healthy: boolean;
    service: ExternalService;
};
export type RequestApproved = {
    approvedBy: string;
    auto: boolean;
    kind: MediaKind;
    profile: string;
    request: string;
    scope: string;
    seasons: number[];
    tmdb: number;
    user: string;
};
export type RequestAvailable = {
    request: string;
    title: string;
    user: string;
};
export type RequestCancelled = {
    request: string;
    user: string;
};
export type RequestCreated = {
    kind: MediaKind;
    request: string;
    scope: string;
    seasons: number[];
    tmdb: number;
    user: string;
};
export type RequestDeclined = {
    reason: string;
    request: string;
    user: string;
};
export type RequestLinked = {
    request: string;
    title: string;
    user: string;
};
export type SubtitleAdded = {
    episodes: string[];
    forced: boolean;
    language: string;
    mediaFile: string;
    replaces: boolean;
    sdh: boolean;
    source: SubtitleSource;
    synced: boolean;
    title: string;
};
export type SubtitleMissing = {
    forced: boolean;
    language: string;
    mediaFile: string;
    reason: MissingReason;
};
export type SkipReason = "EXCLUDED" | "HDR_DYNAMIC" | "ALREADY_TARGET" | "LOW_BITRATE" | "NOT_WORTH_IT" | "NO_CAPABLE_AGENT" | "FAILED_CHECKS";
export type TranscodeSkipped = {
    detail: string;
    mediaFile: string;
    reason: SkipReason;
};
export type TranscodeStats = {
    agent: string;
    bitDepth: number;
    droppedAudio: number[];
    droppedSubs: number[];
    durationSec: number;
    encoder: string;
    newSize: number;
    oldSize: number;
    videoCodec: string;
    vmafMean: number | null;
};
export type TranscodeVerified = {
    job: string;
    mediaFile: string;
    sha256: string;
    sourceETag: string;
    stagedPath: string;
    stats: TranscodeStats;
};
export type WhisperCompleted = {
    job: string;
    language: string;
    mediaFile: string;
    stagedPath: string;
};
export type LiveEvents = {
    "acquisition.CutoffMet": CutoffMet;
    "acquisition.DownloadCompleted": DownloadCompleted;
    "acquisition.DownloadFailed": DownloadFailed;
    "acquisition.DownloadProgressed": DownloadProgressed;
    "acquisition.DownloadRemoved": DownloadRemoved;
    "acquisition.ReleaseGrabbed": ReleaseGrabbed;
    "acquisition.ReleaseRejected": ReleaseRejected;
    "acquisition.SearchCompleted": SearchCompleted;
    "acquisition.SearchResultsReceived": SearchResultsReceived;
    "acquisition.SearchStarted": SearchStarted;
    "activity.AttentionChanged": AttentionChanged;
    "activity.NotificationCreated": NotificationCreated;
    "activity.ProjectionUpdated": ProjectionUpdated;
    "catalog.EpisodeGroupChanged": EpisodeGroupChanged;
    "catalog.EpisodesAnnounced": EpisodesAnnounced;
    "catalog.LanguagesChanged": LanguagesChanged;
    "catalog.MonitoringChanged": MonitoringChanged;
    "catalog.ProfileChanged": ProfileChanged;
    "catalog.ScanFolderMatched": ScanFolderMatched;
    "catalog.TitleAdded": TitleAdded;
    "catalog.TitleRemoved": TitleRemoved;
    "catalog.WantedReleased": WantedReleased;
    "library.FileDeleted": FileDeleted;
    "library.FileImported": FileImported;
    "library.FileTranscoded": FileTranscoded;
    "library.FolderFound": FolderFound;
    "library.ImportFailed": ImportFailed;
    "library.ImportRemoved": ImportRemoved;
    "library.ItemAvailable": ItemAvailable;
    "platform.MigrationProgressed": MigrationProgressed;
    "platform.ServiceHealthChanged": ServiceHealthChanged;
    "requests.IssueActionRequested": IssueActionRequested;
    "requests.IssueCommented": IssueCommented;
    "requests.IssueReported": IssueReported;
    "requests.IssueResolved": IssueResolved;
    "requests.RequestApproved": RequestApproved;
    "requests.RequestAvailable": RequestAvailable;
    "requests.RequestCancelled": RequestCancelled;
    "requests.RequestCreated": RequestCreated;
    "requests.RequestDeclined": RequestDeclined;
    "requests.RequestLinked": RequestLinked;
    "subtitles.CoverageSettled": CoverageSettled;
    "subtitles.SubtitleAdded": SubtitleAdded;
    "subtitles.SubtitleMissing": SubtitleMissing;
    "transcode.AgentOffline": AgentOffline;
    "transcode.AgentOnline": AgentOnline;
    "transcode.JobCancelled": JobCancelled;
    "transcode.JobFailed": JobFailed;
    "transcode.JobProgressed": JobProgressed;
    "transcode.JobQueued": JobQueued;
    "transcode.JobStarted": JobStarted;
    "transcode.TranscodeSkipped": TranscodeSkipped;
    "transcode.TranscodeVerified": TranscodeVerified;
    "transcode.WhisperCompleted": WhisperCompleted;
};
/**
 * What the signed-in user may do with a title's media files
 */
export function getTitleAccess(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleAccessResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/access/titles/${encodeURIComponent(id)}`, {
        ...opts
    }));
}
/**
 * Every blocklist entry, newest first, expired temporary ones included (admin)
 */
export function listBlocklist(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: BlocklistEntryResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/blocklist", {
        ...opts
    }));
}
/**
 * Remove a blocklist entry so its release can be grabbed again (admin)
 */
export function removeBlocklistEntry(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/blocklist/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Custom formats ordered by name (admin)
 */
export function listCustomFormats(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: CustomFormatResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/custom-formats", {
        ...opts
    }));
}
/**
 * Create a custom format (admin)
 */
export function createCustomFormat(customFormatRequest: CustomFormatRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: CustomFormatResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/custom-formats", oazapfts.json({
        ...opts,
        method: "POST",
        body: customFormatRequest
    })));
}
/**
 * Create a format for a release-name term scored -10000 in every profile (admin)
 */
export function blockTerm(blockTermRequest: BlockTermRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: CustomFormatResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/custom-formats/block-term", oazapfts.json({
        ...opts,
        method: "POST",
        body: blockTermRequest
    })));
}
/**
 * Delete a custom format and its scores (admin)
 */
export function deleteCustomFormat(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/custom-formats/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Replace a custom format's name and specs (admin)
 */
export function updateCustomFormat(id: string, updateCustomFormatRequest: UpdateCustomFormatRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: CustomFormatResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/custom-formats/${encodeURIComponent(id)}`, oazapfts.json({
        ...opts,
        method: "PUT",
        body: updateCustomFormatRequest
    })));
}
/**
 * Whether each of a title's files meets its profile's cutoff and may still be upgraded (file managers)
 */
export function listCutoffStatus(title: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: CutoffStatusResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/cutoff${QS.query(QS.explode({
        title
    }))}`, {
        ...opts
    }));
}
/**
 * Blocked-file check, blocked patterns, metadata timeout and stalled limit (admin)
 */
export function getDownloadOptions(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: DownloadOptionsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/download-options", {
        ...opts
    }));
}
/**
 * Change the blocked-file check and download timeouts (admin)
 */
export function setDownloadOptions(downloadOptionsRequest: DownloadOptionsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: DownloadOptionsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/download-options", oazapfts.json({
        ...opts,
        method: "PUT",
        body: downloadOptionsRequest
    })));
}
/**
 * Downloads still in qBittorrent with their last polled progress, newest first; file managers see their titles' only
 */
export function listDownloads(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: DownloadResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/downloads", {
        ...opts
    }));
}
/**
 * Remove a download from qBittorrent, with its data when deleteData is set (file managers)
 */
export function removeDownload(id: string, { deleteData }: {
    deleteData?: boolean;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/downloads/${encodeURIComponent(id)}${QS.query(QS.explode({
        deleteData
    }))}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Sync interval, search timeout and result cache for all indexers (admin)
 */
export function getIndexerOptions(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: IndexerOptionsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/indexer-options", {
        ...opts
    }));
}
/**
 * Change the options that apply to all indexers (admin)
 */
export function setIndexerOptions(indexerOptionsRequest: IndexerOptionsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: IndexerOptionsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/indexer-options", oazapfts.json({
        ...opts,
        method: "PUT",
        body: indexerOptionsRequest
    })));
}
/**
 * List Prowlarr's indexers with Magpie's settings (admin)
 */
export function listIndexers(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: IndexerListResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/indexers", {
        ...opts
    }));
}
/**
 * Pull the indexer list from Prowlarr now (admin)
 */
export function syncIndexers(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: IndexerListResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/indexers/sync", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Replace Magpie's settings for one indexer (admin)
 */
export function updateIndexer(id: number, updateIndexerRequest: UpdateIndexerRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: IndexerResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/indexers/${encodeURIComponent(id)}`, oazapfts.json({
        ...opts,
        method: "PUT",
        body: updateIndexerRequest
    })));
}
/**
 * Quality profiles ordered by name, for profile pickers
 */
export function listProfiles(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ProfileSummaryResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/profiles", {
        ...opts
    }));
}
/**
 * Create a quality profile (admin)
 */
export function createProfile(profileRequest: ProfileRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: ProfileResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/profiles", oazapfts.json({
        ...opts,
        method: "POST",
        body: profileRequest
    })));
}
/**
 * Create a 720P, 1080P or 2160P resolution preset (admin)
 */
export function createProfileFromPreset(fromPresetRequest: FromPresetRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: ProfileResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/profiles/from-preset", oazapfts.json({
        ...opts,
        method: "POST",
        body: fromPresetRequest
    })));
}
/**
 * Delete a quality profile other than the default (admin)
 */
export function deleteProfile(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/profiles/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * A profile with items, groups, sizes and format scores (admin)
 */
export function getProfile(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ProfileResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/profiles/${encodeURIComponent(id)}`, {
        ...opts
    }));
}
/**
 * Replace a quality profile (admin)
 */
export function updateProfile(id: string, updateProfileRequest: UpdateProfileRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ProfileResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/profiles/${encodeURIComponent(id)}`, oazapfts.json({
        ...opts,
        method: "PUT",
        body: updateProfileRequest
    })));
}
/**
 * Radarr's 30 qualities, used for movies and TV
 */
export function listQualities(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: QualityResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/qualities", {
        ...opts
    }));
}
/**
 * RSS sync, backlog sweep and pending check intervals (admin)
 */
export function getAcquisitionSchedules(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SchedulesResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/schedules", {
        ...opts
    }));
}
/**
 * Change the RSS sync and backlog sweep intervals (admin)
 */
export function setAcquisitionSchedules(schedulesRequest: SchedulesRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SchedulesResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/schedules", oazapfts.json({
        ...opts,
        method: "PUT",
        body: schedulesRequest
    })));
}
/**
 * Whether a requested or added title is searched at once (admin)
 */
export function getSearchOptions(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SearchOptionsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/search-options", {
        ...opts
    }));
}
/**
 * Turn searching on title add on or off (admin)
 */
export function setSearchOptions(searchOptionsRequest: SearchOptionsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SearchOptionsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/search-options", oazapfts.json({
        ...opts,
        method: "PUT",
        body: searchOptionsRequest
    })));
}
/**
 * Start a search; results stream to the clients that watch it, and a non-interactive one grabs on its own (file managers)
 */
export function startSearch(startSearchRequest: StartSearchRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: SearchResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/searches", oazapfts.json({
        ...opts,
        method: "POST",
        body: startSearchRequest
    })));
}
/**
 * Cancel a search's in-flight indexer queries (file managers)
 */
export function cancelSearch(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/searches/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * A search's cached state, for reconnect and refresh (file managers)
 */
export function getSearch(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SearchResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/searches/${encodeURIComponent(id)}`, {
        ...opts
    }));
}
/**
 * Grab a release from the search's cached results; override grabs a rejected one (file managers; override is admin)
 */
export function grabRelease(id: string, grabRequest: GrabRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: GrabResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/acquisition/searches/${encodeURIComponent(id)}/grab`, oazapfts.json({
        ...opts,
        method: "POST",
        body: grabRequest
    })));
}
/**
 * Default profile, delay, settle window and TRaSH sync (admin)
 */
export function getAcquisitionSettings(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AcquisitionSettingsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/settings", {
        ...opts
    }));
}
/**
 * Change the default profile, delay, settle window and TRaSH sync (admin)
 */
export function updateAcquisitionSettings(acquisitionSettingsRequest: AcquisitionSettingsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AcquisitionSettingsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/settings", oazapfts.json({
        ...opts,
        method: "PUT",
        body: acquisitionSettingsRequest
    })));
}
/**
 * TRaSH guide profiles as of the last sync (admin)
 */
export function listTrashProfiles(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TrashProfileResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/trash/profiles", {
        ...opts
    }));
}
/**
 * TRaSH sync setting and last attempt (admin)
 */
export function getTrashStatus(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TrashStatusResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/trash/status", {
        ...opts
    }));
}
/**
 * Queue a TRaSH Guides sync now (admin)
 */
export function syncTrash(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: TrashStatusResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/acquisition/trash/sync", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Open attention items, oldest first, without snoozed items or muted titles (admin)
 */
export function getAttention(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AttentionItemResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/activity/attention", {
        ...opts
    }));
}
/**
 * Attention items that cleared on their own since a time, newest first (admin)
 */
export function getResolvedAttention(since: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AttentionItemResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/attention/resolved${QS.query(QS.explode({
        since
    }))}`, {
        ...opts
    }));
}
/**
 * Dismiss one problem; requests and issues cannot be dismissed (admin)
 */
export function dismissAttention(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/attention/${encodeURIComponent(id)}/dismiss`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Hide the problems of the item's title until restored; not for requests and issues (admin)
 */
export function muteAttention(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/attention/${encodeURIComponent(id)}/mute`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Undo a snooze, a dismissal or a mute (admin)
 */
export function restoreAttention(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/attention/${encodeURIComponent(id)}/restore`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Hide an attention item for a day or a week (admin)
 */
export function snoozeAttention(id: string, snoozeAttentionRequest: SnoozeAttentionRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/attention/${encodeURIComponent(id)}/snooze`, oazapfts.json({
        ...opts,
        method: "POST",
        body: snoozeAttentionRequest
    })));
}
/**
 * The global history, newest first (admin)
 */
export function getHistory({ severity, category, q, before, limit }: {
    severity?: Severity;
    category?: HistoryCategory;
    q?: string;
    before?: string;
    limit?: number;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: HistoryEntryResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/history${QS.query(QS.explode({
        severity,
        category,
        q,
        before,
        limit
    }))}`, {
        ...opts
    }));
}
/**
 * The notification kinds your role may subscribe a URL to
 */
export function listNotificationKinds(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: NotificationKindResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/activity/notification-kinds", {
        ...opts
    }));
}
/**
 * Your notification URLs, masked
 */
export function listNotificationUrls(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: NotificationUrlResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/activity/notification-urls", {
        ...opts
    }));
}
/**
 * Add a shoutrrr URL (at most 10 per user)
 */
export function addNotificationUrl(notificationUrlRequest: NotificationUrlRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: NotificationUrlResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/activity/notification-urls", oazapfts.json({
        ...opts,
        method: "POST",
        body: notificationUrlRequest
    })));
}
/**
 * Delete a notification URL
 */
export function deleteNotificationUrl(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/notification-urls/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Change a URL's label or event kinds
 */
export function updateNotificationUrl(id: string, notificationUrlChangeRequest?: NotificationUrlChangeRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: NotificationUrlResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/notification-urls/${encodeURIComponent(id)}`, oazapfts.json({
        ...opts,
        method: "PATCH",
        body: notificationUrlChangeRequest
    })));
}
/**
 * Send a test message to a URL now
 */
export function testNotificationUrl(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/notification-urls/${encodeURIComponent(id)}/test`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Your in-app notifications, newest first, and how many are unread
 */
export function listNotifications({ unread, before, limit }: {
    unread?: boolean;
    before?: string;
    limit?: number;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: NotificationListResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/notifications${QS.query(QS.explode({
        unread,
        before,
        limit
    }))}`, {
        ...opts
    }));
}
/**
 * Mark all your notifications read
 */
export function markAllNotificationsRead(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>("/api/activity/notifications/read-all", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Mark one of your notifications read
 */
export function markNotificationRead(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/notifications/${encodeURIComponent(id)}/read`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Pipeline rows: one title's rows, each listed title's or request's summary row, the active rows, or the recently active titles' summary rows
 */
export function getPipeline({ title, titles, requests, active, recent }: {
    title?: string;
    titles?: string[];
    requests?: string[];
    active?: boolean;
    recent?: boolean;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: PipelineRowResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/pipeline${QS.query(QS.explode({
        title,
        titles,
        requests,
        active,
        recent
    }))}`, {
        ...opts
    }));
}
/**
 * A title's timeline, newest first
 */
export function getTimeline(title: string, { before, limit }: {
    before?: string;
    limit?: number;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TimelineEntryResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/activity/timeline${QS.query(QS.explode({
        title,
        before,
        limit
    }))}`, {
        ...opts
    }));
}
/**
 * TMDB logo and notice for the About page
 */
export function getAttribution(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AttributionResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/catalog/attribution", {
        ...opts
    }));
}
/**
 * Search TMDB, or list this week's trending titles for an empty query
 */
export function discoverTitles({ q }: {
    q?: string;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: DiscoverResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/discover${QS.query(QS.explode({
        q
    }))}`, {
        ...opts
    }));
}
/**
 * One movie or series with its seasons, from the library when tracked, else from TMDB
 */
export function getDiscoverDetail(kind: MediaKind, tmdbId: number, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: DiscoverDetailResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/discover/${encodeURIComponent(kind)}/${encodeURIComponent(tmdbId)}`, {
        ...opts
    }));
}
/**
 * Serve a cached poster, backdrop or logo, resized to the width asked for
 */
export function getTitleImage(titleId: string, kind: string, { w }: {
    w?: number;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: Blob;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/images/${encodeURIComponent(titleId)}/${encodeURIComponent(kind)}${QS.query(QS.explode({
        w
    }))}`, {
        ...opts
    }));
}
/**
 * Get the global wanted languages and the languages a list may hold
 */
export function getWantedLanguages(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: WantedLanguagesResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/catalog/languages", {
        ...opts
    }));
}
/**
 * Replace the global wanted languages, most wanted first (admin)
 */
export function updateWantedLanguages(updateWantedLanguagesRequest: UpdateWantedLanguagesRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: WantedLanguagesResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/catalog/languages", oazapfts.json({
        ...opts,
        method: "PUT",
        body: updateWantedLanguagesRequest
    })));
}
/**
 * Library folders a scan couldn't match with certainty, oldest first (admin)
 */
export function listScanReview(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ScanReviewResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/catalog/scan-review", {
        ...opts
    }));
}
/**
 * Leave a folder out of the library; later scans don't ask again (admin)
 */
export function ignoreScanReview(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ScanReviewResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/scan-review/${encodeURIComponent(id)}/ignore`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Match a folder to a TMDB title; creates the title if it's new (admin)
 */
export function matchScanReview(id: string, matchScanReviewRequest: MatchScanReviewRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ScanReviewResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/scan-review/${encodeURIComponent(id)}/match`, oazapfts.json({
        ...opts,
        method: "POST",
        body: matchScanReviewRequest
    })));
}
/**
 * Get the metadata language and release region
 */
export function getCatalogSettings(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: CatalogSettingsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/catalog/settings", {
        ...opts
    }));
}
/**
 * Set the metadata language and release region (admin)
 */
export function updateCatalogSettings(updateCatalogSettingsRequest: UpdateCatalogSettingsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: CatalogSettingsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/catalog/settings", oazapfts.json({
        ...opts,
        method: "PUT",
        body: updateCatalogSettingsRequest
    })));
}
/**
 * List Titles in the library
 */
export function listTitles({ q, kind, monitored, released, ids, sort }: {
    q?: string;
    kind?: MediaKind;
    monitored?: boolean;
    released?: boolean;
    ids?: string[];
    sort?: TitleSort;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles${QS.query(QS.explode({
        q,
        kind,
        monitored,
        released,
        ids,
        sort
    }))}`, {
        ...opts
    }));
}
/**
 * Monitor or unmonitor a movie, some seasons, or a whole series; an empty series scope is rejected (admin)
 */
export function setScopeMonitored(setScopeMonitoredRequest: SetScopeMonitoredRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/catalog/titles/monitoring", oazapfts.json({
        ...opts,
        method: "PUT",
        body: setScopeMonitoredRequest
    })));
}
/**
 * Remove a Title from Magpie for every user and delete its files from disk (admin)
 */
export function removeTitle(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: RemoveTitleResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Get one Title with its seasons and episodes
 */
export function getTitle(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles/${encodeURIComponent(id)}`, {
        ...opts
    }));
}
/**
 * Change a Title's profile or monitoring (admin)
 */
export function updateTitle(id: string, updateTitleRequest?: UpdateTitleRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles/${encodeURIComponent(id)}`, oazapfts.json({
        ...opts,
        method: "PATCH",
        body: updateTitleRequest
    })));
}
/**
 * Number a series by a TMDB episode group, or by aired order for an empty ID (admin)
 */
export function selectEpisodeGroup(id: string, selectEpisodeGroupRequest?: SelectEpisodeGroupRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles/${encodeURIComponent(id)}/episode-group`, oazapfts.json({
        ...opts,
        method: "PUT",
        body: selectEpisodeGroupRequest
    })));
}
/**
 * List TMDB's episode groups for a series
 */
export function listEpisodeGroups(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: EpisodeGroupResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles/${encodeURIComponent(id)}/episode-groups`, {
        ...opts
    }));
}
/**
 * Monitor or unmonitor one episode (admin)
 */
export function updateEpisode(id: string, episodeId: string, updateEpisodeRequest?: UpdateEpisodeRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles/${encodeURIComponent(id)}/episodes/${encodeURIComponent(episodeId)}`, oazapfts.json({
        ...opts,
        method: "PATCH",
        body: updateEpisodeRequest
    })));
}
/**
 * Set or clear a Title's wanted-languages override (admin)
 */
export function updateTitleLanguages(id: string, updateTitleLanguagesRequest: UpdateTitleLanguagesRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles/${encodeURIComponent(id)}/languages`, oazapfts.json({
        ...opts,
        method: "PUT",
        body: updateTitleLanguagesRequest
    })));
}
/**
 * Refresh a Title's metadata and images from TMDB now (admin)
 */
export function refreshTitle(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: RefreshTitleResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles/${encodeURIComponent(id)}/refresh`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Monitor or unmonitor a season and all its episodes (admin)
 */
export function updateSeason(id: string, n: number, updateSeasonRequest?: UpdateSeasonRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/catalog/titles/${encodeURIComponent(id)}/seasons/${encodeURIComponent(n)}`, oazapfts.json({
        ...opts,
        method: "PATCH",
        body: updateSeasonRequest
    })));
}
/**
 * Every API key ordered by name, without its text (admin)
 */
export function listApiKeys(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ApiKeyResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/api-keys", {
        ...opts
    }));
}
/**
 * Create an API key that acts as the signed-in admin; only this answer has its text (admin)
 */
export function createApiKey(createApiKeyRequest: CreateApiKeyRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: CreatedApiKeyResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/api-keys", oazapfts.json({
        ...opts,
        method: "POST",
        body: createApiKeyRequest
    })));
}
/**
 * Delete an API key, which stops working at once (admin)
 */
export function deleteApiKey(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/identity/api-keys/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Permissions new Jellyfin users start with (admin)
 */
export function getUserDefaults(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: Permissions;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/defaults", {
        ...opts
    }));
}
/**
 * Set the permissions new Jellyfin users start with (admin)
 */
export function setUserDefaults(userDefaultsRequest: UserDefaultsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: Permissions;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/defaults", oazapfts.json({
        ...opts,
        method: "PUT",
        body: userDefaultsRequest
    })));
}
/**
 * Make the local admin and a Jellyfin user one user, with everything of both (local admin)
 */
export function mergeLocalAdmin(mergeLocalAdminRequest: MergeLocalAdminRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MeResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/local-admin/merge", oazapfts.json({
        ...opts,
        method: "POST",
        body: mergeLocalAdminRequest
    })));
}
/**
 * Change the local admin's password (local admin)
 */
export function changeLocalAdminPassword(changePasswordRequest: ChangePasswordRequest, { magpieSession }: {
    magpieSession?: string;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: PasswordChangedResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/local-admin/password", oazapfts.json({
        ...opts,
        method: "PUT",
        body: changePasswordRequest
    })));
}
/**
 * Sign in with a Jellyfin username and password
 */
export function signInJellyfin(credentialsRequest: CredentialsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MeResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/login/jellyfin", oazapfts.json({
        ...opts,
        method: "POST",
        body: credentialsRequest
    })));
}
/**
 * Sign in as the local admin
 */
export function signInLocal(credentialsRequest: CredentialsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MeResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/login/local", oazapfts.json({
        ...opts,
        method: "POST",
        body: credentialsRequest
    })));
}
/**
 * What the sign-in page offers besides the local admin
 */
export function getSignInMethods(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SignInMethodsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/login/methods", {
        ...opts
    }));
}
/**
 * Start a Jellyfin Quick Connect sign-in; returns the code to approve and a handle to poll
 */
export function startQuickConnect(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: QuickConnectStartResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/login/quick-connect", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Poll a Quick Connect sign-in: 202 while pending, a session once approved, 410 once expired
 */
export function pollQuickConnect(handle: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: QuickConnectPollResponse;
    } | {
        status: 202;
        data: QuickConnectPollResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/identity/login/quick-connect/${encodeURIComponent(handle)}`, {
        ...opts
    }));
}
/**
 * Delete the current session
 */
export function signOut({ magpieSession }: {
    magpieSession?: string;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SignedOutResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/logout", {
        ...opts,
        method: "POST"
    }));
}
/**
 * The signed-in user and their permissions
 */
export function getMe(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MeResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/me", {
        ...opts
    }));
}
/**
 * Save the signed-in user's choices; onlyOwnTitles also changes their Jellyfin account
 */
export function setMyPreferences(preferencesRequest: PreferencesRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MeResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/me/preferences", oazapfts.json({
        ...opts,
        method: "PUT",
        body: preferencesRequest
    })));
}
/**
 * Create the local admin while no admin exists, and sign them in
 */
export function setupAdmin(credentialsRequest: CredentialsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MeResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/setup/admin", oazapfts.json({
        ...opts,
        method: "POST",
        body: credentialsRequest
    })));
}
/**
 * The first-run wizard steps and what the admin did with each (admin)
 */
export function getSetupProgress(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SetupProgressResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/setup/progress", {
        ...opts
    }));
}
/**
 * End the first-run wizard once every required step is done (admin)
 */
export function finishSetup(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SetupProgressResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/setup/progress/finish", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Mark a wizard step done or skipped; a connection step must pass a check of the saved values (admin)
 */
export function setSetupStep(step: SetupStep, setupStepRequest: SetupStepRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SetupProgressResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/identity/setup/progress/steps/${encodeURIComponent(step)}`, oazapfts.json({
        ...opts,
        method: "PUT",
        body: setupStepRequest
    })));
}
/**
 * Whether Jellyfin users may sign in (admin)
 */
export function getSignInSettings(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SignInSettings;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/sign-in-settings", {
        ...opts
    }));
}
/**
 * Allow or stop Jellyfin sign-in; the local admin always stays available (admin)
 */
export function setSignInSettings(signInSettings: SignInSettings, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SignInSettings;
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/sign-in-settings", oazapfts.json({
        ...opts,
        method: "PUT",
        body: signInSettings
    })));
}
/**
 * Every user ordered by username (admin)
 */
export function listUsers(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: UserResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/identity/users", {
        ...opts
    }));
}
/**
 * Change a user's role, permissions or disabled flag (admin)
 */
export function updateUser(id: string, updateUserRequest?: UpdateUserRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: UserResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/identity/users/${encodeURIComponent(id)}`, oazapfts.json({
        ...opts,
        method: "PATCH",
        body: updateUserRequest
    })));
}
/**
 * Wanted episodes, those with a file and those available, and size per title, in input order or sorted (admin)
 */
export function getCoverage({ titles, sort }: {
    titles?: string[];
    sort?: CoverageSort;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleCoverageResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/library/coverage${QS.query(QS.explode({
        titles,
        sort
    }))}`, {
        ...opts
    }));
}
/**
 * One title's media files (file managers), or several titles' files in input order (admin); newest first per title
 */
export function listMediaFiles({ title, titles, transcoded }: {
    title?: string;
    titles?: string[];
    transcoded?: boolean;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MediaFileResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/library/files${QS.query(QS.explode({
        title,
        titles,
        transcoded
    }))}`, {
        ...opts
    }));
}
/**
 * Delete a media file from disk; other contexts drop what they keep for it (file managers)
 */
export function deleteMediaFile(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/library/files/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * One media file with its media info (file managers)
 */
export function getMediaFile(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MediaFileResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/library/files/${encodeURIComponent(id)}`, {
        ...opts
    }));
}
/**
 * Whether qBittorrent's download folder shares a filesystem with each root folder (admin)
 */
export function getHardlinkCheck(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: HardlinkCheckResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/hardlink-check", {
        ...opts
    }));
}
/**
 * Imports in the given statuses, most recently changed first (admin)
 */
export function listImports(status: ImportStatus[], opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ImportResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/library/imports${QS.query(QS.explode({
        status
    }))}`, {
        ...opts
    }));
}
/**
 * Remove & blocklist a failed or manual import; Acquisition drops its download and grabs another (admin)
 */
export function removeImport(downloadId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/library/imports/${encodeURIComponent(downloadId)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Import a failed or manual import with a file → episodes mapping (admin)
 */
export function importManually(downloadId: string, manualImportRequest: ManualImportRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: ImportResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/library/imports/${encodeURIComponent(downloadId)}/manual`, oazapfts.json({
        ...opts,
        method: "POST",
        body: manualImportRequest
    })));
}
/**
 * Run a failed or manual import again (admin)
 */
export function retryImport(downloadId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: ImportResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/library/imports/${encodeURIComponent(downloadId)}/retry`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Root folders with their hardlink check (admin)
 */
export function listRootFolders(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: RootFolderResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/library/root-folders", {
        ...opts
    }));
}
/**
 * Add a root folder; it must exist and be writable (admin)
 */
export function addRootFolder(addRootFolderRequest: AddRootFolderRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: RootFolderResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/root-folders", oazapfts.json({
        ...opts,
        method: "POST",
        body: addRootFolderRequest
    })));
}
/**
 * Forget a root folder and stop tracking its media files; the files stay on disk (admin)
 */
export function removeRootFolder(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/library/root-folders/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * The last library scan and the folders scans have found (admin)
 */
export function getLibraryScan(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: LibraryScanResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/scan", {
        ...opts
    }));
}
/**
 * Scan the root folders for folders Magpie doesn't know yet; nothing happens while one runs (admin)
 */
export function startLibraryScan(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: LibraryScanResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/scan", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Choose whether matched folders are renamed to the fixed naming (admin)
 */
export function setLibraryScanOptions(scanOptionsRequest: ScanOptionsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: LibraryScanResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/scan/options", oazapfts.json({
        ...opts,
        method: "PUT",
        body: scanOptionsRequest
    })));
}
/**
 * Disk usage, every title's size and plays, and what to delete (admin)
 */
export function getStorage(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: StorageResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/storage", {
        ...opts
    }));
}
/**
 * Delete media files from disk; stops at the first that fails (admin)
 */
export function deleteMediaFiles(deleteFilesRequest: DeleteFilesRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/storage/delete", oazapfts.json({
        ...opts,
        method: "POST",
        body: deleteFilesRequest
    })));
}
/**
 * Hide a movie, season or series from the suggestions, or show it again (admin)
 */
export function setStorageKeep(storageKeepRequest: StorageKeepRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/storage/keep", oazapfts.json({
        ...opts,
        method: "PUT",
        body: storageKeepRequest
    })));
}
/**
 * Copy Jellyfin's play history now; nothing happens while a sync runs (admin)
 */
export function syncWatchHistory(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: WatchSyncResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/storage/sync", {
        ...opts,
        method: "POST"
    }));
}
/**
 * The thresholds the storage suggestions use (admin)
 */
export function getStorageThresholds(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: StorageThresholdsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/storage/thresholds", {
        ...opts
    }));
}
/**
 * Change the thresholds the storage suggestions use; a zero turns a rule off (admin)
 */
export function setStorageThresholds(storageThresholdsRequest: StorageThresholdsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: StorageThresholdsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/library/storage/thresholds", oazapfts.json({
        ...opts,
        method: "PUT",
        body: storageThresholdsRequest
    })));
}
/**
 * The Magpie version and build date
 */
export function getAbout(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AboutResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/about", {
        ...opts
    }));
}
/**
 * List database backups, newest first (admin)
 */
export function listBackups(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: BackupResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/backups", {
        ...opts
    }));
}
/**
 * Back up the database now (admin)
 */
export function createBackup(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: BackupResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/backups", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Restore a backup and restart the server (admin)
 */
export function restoreBackup(name: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: RestoreResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/platform/backups/${encodeURIComponent(name)}/restore`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * External service connections with masked secrets and health (admin)
 */
export function getConnections(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ConnectionsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/connections", {
        ...opts
    }));
}
/**
 * Change the connections named in the body and re-check them (admin)
 */
export function updateConnections(updateConnectionsRequest?: UpdateConnectionsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ConnectionsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/connections", oazapfts.json({
        ...opts,
        method: "PUT",
        body: updateConnectionsRequest
    })));
}
/**
 * Probe unsaved values for one connection without saving them (admin)
 */
export function probeConnection(service: string, probeConnectionRequest?: ProbeConnectionRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ServiceHealthResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/platform/connections/${encodeURIComponent(service)}/probe`, oazapfts.json({
        ...opts,
        method: "POST",
        body: probeConnectionRequest
    })));
}
/**
 * Forget the import to start over; anything committed stays (admin)
 */
export function resetMigration(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration", {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * The Sonarr/Radarr import: connections, paths, dry-run report, review queues and summary (admin)
 */
export function getMigration(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MigrationResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration", {
        ...opts
    }));
}
/**
 * Import the plan, or resume a failed commit; runs in the background (admin)
 */
export function startMigrationCommit(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: MigrationResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration/commit", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Connect or skip Sonarr or Radarr; checks the version (Sonarr ≥ 4.0) and reads its root folders (admin)
 */
export function connectMigrationSource(migrationConnectRequest: MigrationConnectRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MigrationResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration/connections", oazapfts.json({
        ...opts,
        method: "PUT",
        body: migrationConnectRequest
    })));
}
/**
 * Confirm the manual cutover checklist; Commit needs it (admin)
 */
export function setMigrationCutover(migrationCutoverRequest?: MigrationCutoverRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MigrationResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration/cutover", oazapfts.json({
        ...opts,
        method: "PUT",
        body: migrationCutoverRequest
    })));
}
/**
 * Read both apps and plan the import without writing anything; runs in the background (admin)
 */
export function startMigrationDryRun(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: MigrationResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration/dry-run", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Choose folder renames and alias import (admin)
 */
export function setMigrationOptions(migrationOptionsRequest?: MigrationOptionsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MigrationResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration/options", oazapfts.json({
        ...opts,
        method: "PUT",
        body: migrationOptionsRequest
    })));
}
/**
 * Set where each app's root folder is as the server sees it (admin)
 */
export function setMigrationPaths(migrationPathsRequest: MigrationPathsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MigrationResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration/paths", oazapfts.json({
        ...opts,
        method: "PUT",
        body: migrationPathsRequest
    })));
}
/**
 * Check that the server can read and write a folder (admin)
 */
export function checkMigrationPath(migrationPathCheckRequest?: MigrationPathCheckRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MigrationPathCheck;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration/paths/check", oazapfts.json({
        ...opts,
        method: "POST",
        body: migrationPathCheckRequest
    })));
}
/**
 * Settle one review item (admin)
 */
export function decideMigrationReview(migrationDecisionRequest: MigrationDecisionRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MigrationResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration/reviews", oazapfts.json({
        ...opts,
        method: "POST",
        body: migrationDecisionRequest
    })));
}
/**
 * Settle every open item of a queue with its default (admin)
 */
export function skipMigrationReviewQueue(migrationSkipQueueRequest: MigrationSkipQueueRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MigrationResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/platform/migration/reviews/skip", oazapfts.json({
        ...opts,
        method: "POST",
        body: migrationSkipQueueRequest
    })));
}
/**
 * Search TMDB for a title to match an unmatched one to (admin)
 */
export function searchMigrationTitle(kind: MediaKind, q: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MigrationCandidate[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/platform/migration/search${QS.query(QS.explode({
        kind,
        q
    }))}`, {
        ...opts
    }));
}
/**
 * Requests the viewer may see, newest first: their own unless they may view others'
 */
export function listRequests({ status, userId, titleId, count }: {
    status?: RequestStatus[];
    userId?: string;
    titleId?: string;
    count?: boolean;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: RequestListResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests${QS.query(QS.explode({
        status,
        userId,
        titleId,
        count
    }))}`, {
        ...opts
    }));
}
/**
 * Request a movie, a whole series or chosen seasons; admins and auto-approved users are approved at once
 */
export function createRequest(createRequestRequest: CreateRequestRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: RequestResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/requests", oazapfts.json({
        ...opts,
        method: "POST",
        body: createRequestRequest
    })));
}
/**
 * Issues the viewer may see, newest first: their own unless they may view others' requests
 */
export function listIssues({ status, userId, titleId, count }: {
    status?: string[];
    userId?: string;
    titleId?: string;
    count?: boolean;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: IssueListResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/issues${QS.query(QS.explode({
        status,
        userId,
        titleId,
        count
    }))}`, {
        ...opts
    }));
}
/**
 * Report a problem with a Title or one episode (needs the report-issues toggle)
 */
export function reportIssue(reportIssueRequest: ReportIssueRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: IssueResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/requests/issues", oazapfts.json({
        ...opts,
        method: "POST",
        body: reportIssueRequest
    })));
}
/**
 * One issue with its comment thread
 */
export function getIssue(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: IssueThreadResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/issues/${encodeURIComponent(id)}`, {
        ...opts
    }));
}
/**
 * Fix an open issue: blocklist and re-grab, or re-run subtitles (admin)
 */
export function requestIssueAction(id: string, issueActionRequest: IssueActionRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: IssueResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/issues/${encodeURIComponent(id)}/actions`, oazapfts.json({
        ...opts,
        method: "POST",
        body: issueActionRequest
    })));
}
/**
 * Reply on an issue (its reporter or an admin)
 */
export function commentIssue(id: string, commentIssueRequest: CommentIssueRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 201;
        data: IssueCommentResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/issues/${encodeURIComponent(id)}/comments`, oazapfts.json({
        ...opts,
        method: "POST",
        body: commentIssueRequest
    })));
}
/**
 * Close an issue by hand (its reporter or an admin)
 */
export function resolveIssue(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: IssueResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/issues/${encodeURIComponent(id)}/resolve`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * The Titles in the viewer's library
 */
export function getMyLibrary(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: MyLibraryResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/requests/library", {
        ...opts
    }));
}
/**
 * Remove a Title from the viewer's library and delete their requests for it; the last owner's removal deletes the Title and its files
 */
export function removeFromMyLibrary(titleId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/library/${encodeURIComponent(titleId)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * The users who have the Title in their library (admin)
 */
export function getTitleOwners(titleId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleOwnersResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/titles/${encodeURIComponent(titleId)}/owners`, {
        ...opts
    }));
}
/**
 * Each season of a tracked series: whether Magpie monitors it and whether an open request covers it
 */
export function getTitleRequestSeasons(titleId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TitleSeasonsResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/titles/${encodeURIComponent(titleId)}/seasons`, {
        ...opts
    }));
}
/**
 * Cancel your own pending request
 */
export function cancelRequest(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * One request with its item progress
 */
export function getRequest(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: RequestResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/${encodeURIComponent(id)}`, {
        ...opts
    }));
}
/**
 * Approve a pending request, optionally with another profile (admin)
 */
export function approveRequest(id: string, approveRequestRequest?: ApproveRequestRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: RequestResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/${encodeURIComponent(id)}/approve`, oazapfts.json({
        ...opts,
        method: "POST",
        body: approveRequestRequest
    })));
}
/**
 * Decline a pending request (admin)
 */
export function declineRequest(id: string, declineRequestRequest?: DeclineRequestRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: RequestResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/${encodeURIComponent(id)}/decline`, oazapfts.json({
        ...opts,
        method: "POST",
        body: declineRequestRequest
    })));
}
/**
 * Approve a failed request again (admin)
 */
export function retryRequest(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: RequestResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/requests/${encodeURIComponent(id)}/retry`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * A media file's subtitles and wanted-language coverage (file managers)
 */
export function getFileSubtitles(mediaFileId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: FileSubtitlesResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/subtitles/files/${encodeURIComponent(mediaFileId)}`, {
        ...opts
    }));
}
/**
 * Scored OpenSubtitles results for one language of the file, best first (file managers)
 */
export function listSubtitleCandidates(mediaFileId: string, language: string, { forced }: {
    forced?: boolean;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: CandidateResponse[];
    } | {
        status: number;
        data: Problem;
    }>(`/api/subtitles/files/${encodeURIComponent(mediaFileId)}/candidates${QS.query(QS.explode({
        language,
        forced
    }))}`, {
        ...opts
    }));
}
/**
 * Download a candidate, sync it and store it as the file's sidecar (file managers)
 */
export function downloadSubtitle(mediaFileId: string, downloadSubtitleRequest: DownloadSubtitleRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: FileSubtitlesResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/subtitles/files/${encodeURIComponent(mediaFileId)}/download`, oazapfts.json({
        ...opts,
        method: "POST",
        body: downloadSubtitleRequest
    })));
}
/**
 * Search the file's missing languages now, skipping the backoff (file managers)
 */
export function searchFileSubtitles(mediaFileId: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: FileSubtitlesResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/subtitles/files/${encodeURIComponent(mediaFileId)}/search`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * OpenSubtitles downloads left today (admin)
 */
export function getSubtitleQuota(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: QuotaResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/subtitles/quota", {
        ...opts
    }));
}
/**
 * Whisper, auto-sync, score thresholds and the upgrade window (admin)
 */
export function getSubtitleSettings(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SubtitleSettingsBody;
    } | {
        status: number;
        data: Problem;
    }>("/api/subtitles/settings", {
        ...opts
    }));
}
/**
 * Replace the subtitle settings (admin)
 */
export function setSubtitleSettings(subtitleSettingsBody: SubtitleSettingsBody, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: SubtitleSettingsBody;
    } | {
        status: number;
        data: Problem;
    }>("/api/subtitles/settings", oazapfts.json({
        ...opts,
        method: "PUT",
        body: subtitleSettingsBody
    })));
}
/**
 * Remove a sidecar subtitle (file managers)
 */
export function deleteSubtitle(subtitleId: string, { block }: {
    block?: boolean;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/subtitles/${encodeURIComponent(subtitleId)}${QS.query(QS.explode({
        block
    }))}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Agents with devices and tested capabilities, by hostname (admin)
 */
export function listAgents(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AgentResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/transcode/agents", {
        ...opts
    }));
}
/**
 * Set an agent's slots override, transfer mode and draining (admin)
 */
export function updateAgent(id: string, updateAgentRequest: UpdateAgentRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AgentResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/transcode/agents/${encodeURIComponent(id)}`, oazapfts.json({
        ...opts,
        method: "PATCH",
        body: updateAgentRequest
    })));
}
/**
 * Ask a connected agent to re-run its capability tests (admin)
 */
export function retestAgent(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: RetestResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/transcode/agents/${encodeURIComponent(id)}/retest`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Queued backlog jobs, eligible files and skips per reason (admin)
 */
export function getTranscodeBacklog(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: BacklogResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/transcode/backlog", {
        ...opts
    }));
}
/**
 * Re-evaluate every eligible and skipped file against the current policy, in the background (admin)
 */
export function sweepTranscodeBacklog(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 202;
        data: BacklogResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/transcode/backlog/sweep", {
        ...opts,
        method: "POST"
    }));
}
/**
 * Titles and root folders kept out of transcoding (admin)
 */
export function listTranscodeExclusions(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ExclusionResponse[];
    } | {
        status: number;
        data: Problem;
    }>("/api/transcode/exclusions", {
        ...opts
    }));
}
/**
 * End an exclusion and evaluate its files again (admin)
 */
export function includeInTranscoding(scope: ExclusionScope, ref: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/transcode/exclusions/${encodeURIComponent(scope)}/${encodeURIComponent(ref)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Keep a title or root folder out of transcoding; its queued jobs are cancelled (admin)
 */
export function excludeFromTranscoding(scope: ExclusionScope, ref: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: ExclusionResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/transcode/exclusions/${encodeURIComponent(scope)}/${encodeURIComponent(ref)}`, {
        ...opts,
        method: "PUT"
    }));
}
/**
 * Jobs agents hold, then queued jobs in offer order, then finished ones (admin)
 */
export function listTranscodeJobs({ state, kind, limit, offset }: {
    state?: JobState[];
    kind?: JobKind;
    limit?: number;
    offset?: number;
} = {}, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: JobListResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/transcode/jobs${QS.query(QS.explode({
        state,
        kind,
        limit,
        offset
    }))}`, {
        ...opts
    }));
}
/**
 * Delete a FAILED or NOT_WORTH_IT job (admin)
 */
export function dismissTranscodeJob(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 204;
    } | {
        status: number;
        data: Problem;
    }>(`/api/transcode/jobs/${encodeURIComponent(id)}`, {
        ...opts,
        method: "DELETE"
    }));
}
/**
 * Cancel an unfinished job; its agent drops it (admin)
 */
export function cancelTranscodeJob(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: JobResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/transcode/jobs/${encodeURIComponent(id)}/cancel`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * Queue a FAILED or NOT_WORTH_IT job again from its first attempt (admin)
 */
export function retryTranscodeJob(id: string, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: JobResponse;
    } | {
        status: number;
        data: Problem;
    }>(`/api/transcode/jobs/${encodeURIComponent(id)}/retry`, {
        ...opts,
        method: "POST"
    }));
}
/**
 * The agent shared secret from MAGPIE_AGENT_SECRET, masked and for copying (admin)
 */
export function getAgentSecret(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: AgentSecretResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/transcode/secret", {
        ...opts
    }));
}
/**
 * Transcode settings (admin)
 */
export function getTranscodeSettings(opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TranscodeSettingsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/transcode/settings", {
        ...opts
    }));
}
/**
 * Update transcode settings; a policy change re-evaluates the backlog (admin)
 */
export function updateTranscodeSettings(updateTranscodeSettingsRequest: UpdateTranscodeSettingsRequest, opts?: Oazapfts.RequestOpts) {
    return oazapfts.ok(oazapfts.fetchJson<{
        status: 200;
        data: TranscodeSettingsResponse;
    } | {
        status: number;
        data: Problem;
    }>("/api/transcode/settings", oazapfts.json({
        ...opts,
        method: "PUT",
        body: updateTranscodeSettingsRequest
    })));
}
