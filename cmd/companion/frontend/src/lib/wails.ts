export interface PreflightCheck {
  id: string;
  label: string;
  ok: boolean;
  detail: string;
  fix_steps?: string;
}

export interface PreflightReport {
  ok: boolean;
  sdk: string;
  sdkmanager?: string;
  can_auto_install?: boolean;
  checks: PreflightCheck[];
}

export interface EmuStatus {
  sdk: string;
  image: string;
  error?: string;
  avd: boolean;
  state: 'stopped' | 'booting' | 'running' | 'error';
  installed: boolean;
  screenshots: string[];
  cores: number;
  ram_mb: number;
}

export interface Profile {
  id: number;
  name: string;
  class: string;
  elements: string[];
  level: number;
  server: string;
  budget: number;
  playtime: number;
  professions: string[];
  wisdom: number;
  prospection: number;
  bonus_pack: boolean;
  locale: string;
  watchlist: string[];
}

export interface OllamaConfig {
  provider?: string;
  endpoint: string;
  model: string;
  vision_model: string;
  keep_alive?: string;
  openai_endpoint?: string;
  openai_api_key?: string;
  openai_model?: string;
  enabled: boolean;
}

export interface AppSettings {
  active_profile_id: number;
  hdv_crop_box: { x: number; y: number; width: number; height: number };
  hotkeys: { fight_screenshot: string; market_screenshot: string };
  ollama: OllamaConfig;
  always_on_top: boolean;
}

export interface PriceEntry {
  id: number;
  server: string;
  item_id: number;
  item_name: string;
  price_unit: number;
  price_10: number;
  price_100: number;
  source: string;
  observed_at: string;
  stale: boolean;
  freshness: 'fresh' | 'aging' | 'stale' | 'missing';
}

export interface ShoppingLine {
  item_id: number;
  item_name: string;
  required_qty: number;
  count_1: number;
  count_10: number;
  count_100: number;
  leftover_qty: number;
  cost: number;
  freshness: string;
  shared_count: number;
  missing: boolean;
}

export interface CraftAnalysis {
  result_id: number;
  result_name: string;
  profession: string;
  level: number;
  qty: number;
  item_tag: 'gear' | 'stackable';
  ingredient_cost: number;
  sell_price: number;
  listing_fee: number;
  mod_fee_estimate: number;
  capital_required: number;
  breakeven_price: number;
  net_profit: number;
  roi_percent: number;
  missing_prices: number;
  stale_prices: number;
  freshness: 'fresh' | 'aging' | 'stale' | 'missing';
  matches_profession: boolean;
  within_budget: boolean;
  shared_ingredients?: string[];
  shopping_list?: ShoppingLine[];
}

export interface PriceCheckItem {
  item_id: number;
  item_name: string;
  status: 'missing' | 'stale';
  used_by_recipes: number;
  professions: string[];
  priority: boolean;
}

export interface GameItem {
  id: number;
  name: string;
  type: string;
  level: number;
}

export interface VisionHealth {
  ok: boolean;
  provider: string;
  endpoint: string;
  vision_model: string;
  model_installed: boolean;
  available_models?: string[];
  message: string;
  pull_command?: string;
}

export interface MatchCandidate {
  item_id: number;
  item_name: string;
  item_type: string;
  score: number;
}

export interface Anomaly {
  code: string;
  severity: 'high' | 'warn';
  message: string;
}

export interface HDVJob {
  id: string;
  screenshot_name: string;
  thumbnail_data_uri?: string;
  status: 'queued' | 'processing' | 'done' | 'error';
  view_type?: string;
  error?: string;
  created_at: string;
}

export interface StagedRow {
  row_id: string;
  raw_name: string;
  selected_item_id: number;
  selected_item_name: string;
  candidates?: MatchCandidate[];
  view_type: string;
  price_1: number;
  price_10: number;
  price_100: number;
  second_lowest_price?: number;
  checked: boolean;
  anomalies?: Anomaly[];
  sources: string[];
  thumbnail_data_uri?: string;
}

export interface HDVQueueSnapshot {
  jobs: HDVJob[];
  rows: StagedRow[];
}

export interface CommitSummary {
  saved_count: number;
  server: string;
  top_craft?: string;
  top_profit?: number;
  top_roi?: number;
  message: string;
}

export interface DropROI {
  monster_name: string;
  item_id: number;
  item_name: string;
  base_rate: number;
  effective_rate: number;
  pp_threshold?: number;
  unit_price: number;
  expected_kamas: number;
  missing_price: boolean;
}

export interface FarmSpotRank {
  zone_id: string;
  zone_name: string;
  sub_areas?: string[];
  level_range: string;
  expected_kamas_per_fight: number;
  fights_per_hr: number;
  speed_source: 'learned' | 'default';
  session_count: number;
  total_fights_logged: number;
  price_source: 'hdv' | 'partial-hdv' | 'baseline';
  missing_drop_prices: number;
  kamas_per_hr: number;
  xp_per_hr: number;
  bonus_pack_applied: boolean;
  drop_multiplier: number;
  xp_multiplier: number;
  key_drops: string[];
  drops?: DropROI[];
  recommended: string;
  in_bracket: boolean;
}

export interface FarmSession {
  id: number;
  profile_id: number;
  zone_id: string;
  zone_name: string;
  duration_min: number;
  duration_sec: number;
  fights_done: number;
  kamas_earned: number;
  xp_earned: number;
  notes: string;
  recorded_at: string;
}

export interface Monster {
  id: number;
  name: string;
  level: number;
  is_boss: boolean;
  zone: string;
  hp: number;
  ap: number;
  mp: number;
  resistances?: Record<string, number>;
  notes?: string;
}

export interface BossNote {
  id: number;
  boss_id: number;
  boss_name: string;
  notes: string;
  screenshot_path: string;
  updated_at: string;
}

export interface PlanTask {
  id: string;
  title: string;
  kind: string;
  completed: boolean;
}

export interface PlanView {
  profile_id: number;
  profile_name: string;
  level: number;
  milestone_id: string;
  milestone_title: string;
  min_level: number;
  max_level: number;
  levels_to_next: number;
  gear_hints: string[];
  tasks: PlanTask[];
  completed_count: number;
  total_count: number;
}

export type GoalMode = 'balanced' | 'rush_xp' | 'make_kamas';

export type TrackID = 'dofus_quests' | 'touch_accelerators' | 'daily_checklist' | 'gear_breakpoints';

export interface MilestoneStatus {
  id: string;
  track: TrackID;
  title: string;
  description: string;
  min_level: number;
  max_level: number;
  est_minutes: number;
  xp_weight: number;
  kamas_weight: number;
  priority: number;
  prerequisites?: string[];
  repeatable?: string;
  almanax_offering?: boolean;
  reward_kamas?: number;
  breakpoint_level?: number;
  gear_sets?: string[];
  target_ap_mp?: string;
  estimated_cost?: number;
  linked_items?: string[];
  tags?: string[];
  rewards?: string[];
  completed: boolean;
  unlocked: boolean;
  score: number;
  reason?: string;
  live_cost?: number;
  budget_gap?: number;
  linked_item_name?: string;
  linked_item_price?: number;
  linked_item_freshness?: string;
  class_tip?: string;
}

export interface TrackGroup {
  id: TrackID;
  title: string;
  description: string;
  completed_count: number;
  total_count: number;
  items: MilestoneStatus[];
}

export interface PinnedBuildSummary {
  build_id: number;
  build_name: string;
  target_level: number;
  remaining_cost: number;
  budget_gap: number;
  owned_count: number;
  filled_slots: number;
  missing_prices?: string[];
}

export interface SessionBrief {
  profile_id: number;
  profile_name: string;
  class: string;
  elements: string[];
  level: number;
  budget: number;
  goal_mode: GoalMode;
  session_min: number;
  daily_date: string;
  generated_in_micros: number;
  recommended: MilestoneStatus[];
  recommended_min: number;
  tracks: TrackGroup[];
  next_gear_breakpoint?: MilestoneStatus;
  pinned_build?: PinnedBuildSummary;
  total_completed: number;
  total_milestones: number;
}

export interface CoachSnapshot {
  generated_at: string;
  profile: {
    name: string;
    class: string;
    elements: string[];
    level: number;
    server: string;
    budget: number;
    playtime_min: number;
    professions?: string[];
    wisdom: number;
    prospection: number;
    bonus_pack: boolean;
  };
  goal_mode: GoalMode;
  session_min: number;
  unchecked_milestones: {
    id: string;
    track: TrackID;
    title: string;
    min_level: number;
    max_level: number;
    est_minutes: number;
    reason?: string;
  }[];
  top_fresh_crafts: {
    result_name: string;
    profession: string;
    net_profit: number;
    roi_percent: number;
    capital_required: number;
    freshness: string;
  }[];
  top_farm_spots: {
    zone_name: string;
    level_range: string;
    kamas_per_hr: number;
    xp_per_hr: number;
    price_source: string;
    speed_source: string;
    key_drops?: string[];
    in_bracket: boolean;
  }[];
  next_gear_breakpoint?: {
    breakpoint_level: number;
    title: string;
    gear_sets?: string[];
    target_ap_mp?: string;
    estimated_cost: number;
    budget_gap: number;
  };
}

export interface CoachResponse {
  answer: string;
  model: string;
  provider: string;
  latency_ms: number;
  snapshot: CoachSnapshot;
}

export interface GoalBuild {
  id: number;
  profile_id: number;
  name: string;
  target_level: number;
  slots: Record<string, string>;
  owned_slots: Record<string, boolean>;
  mode_overrides: Record<string, string>;
  is_pinned: boolean;
  notes: string;
  created_at: string;
  updated_at: string;
}

export interface BuildTemplate {
  id: string;
  name: string;
  level: number;
  role: string;
  elements: string[];
  target_ap_mp: string;
  notes: string;
  slots: Record<string, string>;
}

export interface ClassVariation {
  id: string;
  name: string;
  element: 'water' | 'earth' | 'fire' | 'air' | 'wisdom' | 'multi' | string;
  playstyle: string;
  recommended: boolean;
  difficulty: string;
  summary: string;
  stat_allocation: string;
  key_spells: string[];
}

export interface ClassGuide {
  id: string;
  name: string;
  aliases: string[];
  role_summary: string;
  variations: ClassVariation[];
}

export interface RoadmapStage {
  min_level: number;
  max_level: number;
  target_level: number;
  title: string;
  target_ap_mp: string;
  key_sets: string[];
  slots: Record<string, string>;
  progression_tip: string;
  status: 'completed' | 'current' | 'next' | 'upcoming';
}

export interface ClassRoadmap {
  class: ClassGuide;
  variation: ClassVariation;
  current_level: number;
  next_target_level: number;
  stages: RoadmapStage[];
}

export interface SlotPriceLine {
  slot: string;
  slot_label: string;
  item_id: number;
  item_name: string;
  owned: boolean;
  craftable: boolean;
  buy_price: number;
  craft_cost: number;
  recommended_mode: string;
  mode_override: string;
  effective_mode: string;
  missing_buy_price: boolean;
  missing_craft_mats: number;
  freshness?: string;
}

export interface LotMixResult {
  required_qty: number;
  bought_qty: number;
  leftover_qty: number;
  count_1: number;
  count_10: number;
  count_100: number;
  total_cost: number;
  unit_cost: number;
  missing: boolean;
}

export interface ShoppingMaterial {
  item_id: number;
  item_name: string;
  total_qty: number;
  used_by: string[];
  lot_mix: LotMixResult;
  price_unit: number;
  price_10: number;
  price_100: number;
  freshness?: string;
  missing_hdv: boolean;
}

export interface BuildShoppingList {
  build_id: number;
  build_name: string;
  target_level: number;
  is_pinned: boolean;
  server: string;
  profile_budget: number;
  filled_slots: number;
  owned_count: number;
  slots: SlotPriceLine[];
  craft_materials: ShoppingMaterial[];
  total_buy_only_cost: number;
  total_optimal_cost: number;
  owned_value: number;
  remaining_cost: number;
  budget_gap: number;
  craft_savings: number;
  missing_prices: string[];
}

export interface ConditionViolation {
  slot: string;
  item_name: string;
  kind: 'level' | 'class' | 'trophy_set_bonus' | 'min_stat' | 'max_stat' | string;
  message: string;
}

export interface BuildEval {
  total_stats: Record<string, number>;
  item_stats: Record<string, number>;
  set_bonuses: Record<string, number>;
  set_counts: Record<string, number>;
  active_set_bonuses: Record<string, Record<string, number>>;
  total_set_bonus_count: number;
}

export interface UpgradeSuggestion {
  slot: string;
  slot_label: string;
  current_item: string;
  candidate_id: number;
  candidate_name: string;
  candidate_level: number;
  cost: number;
  cost_source: 'buy' | 'craft' | 'unknown' | string;
  missing_price: boolean;
  net_stat_delta: Record<string, number>;
  set_bonus_delta: Record<string, number>;
  score_delta: number;
  roi_per_100k: number;
  safe: boolean;
  breaks_set_ap: boolean;
  breaks_set_mp: boolean;
  warnings?: string[];
  violations?: ConditionViolation[];
}

export interface UpgradeReport {
  build_id: number;
  build_name: string;
  server: string;
  profile_level: number;
  profile_class: string;
  budget: number;
  current_eval: BuildEval;
  current_violations?: ConditionViolation[];
  suggestions: UpgradeSuggestion[];
  rejected_count: number;
}

interface WailsWindow extends Window {
  go?: {
    main?: {
      App?: Record<string, (...args: unknown[]) => Promise<unknown>>;
    };
  };
  runtime?: {
    EventsOn: (event: string, cb: (...data: unknown[]) => void) => () => void;
  };
}

function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const w = window as unknown as WailsWindow;
  const fn = w.go?.main?.App?.[method];
  if (!fn) {
    return Promise.reject(new Error(`Wails binding ${method} not available`));
  }
  return fn(...args) as Promise<T>;
}

export function eventsOn(event: string, cb: (...data: unknown[]) => void): () => void {
  const w = window as unknown as WailsWindow;
  if (!w.runtime?.EventsOn) {
    return () => {};
  }
  return w.runtime.EventsOn(event, cb);
}

export interface CaptureItem {
  filename: string;
  tag: 'fight' | 'market' | 'general';
  timestamp: string;
  size_bytes: number;
  pinned: boolean;
  thumb_data_url: string;
}

export interface FightSearchResult {
  id: number;
  name: string;
  level: number;
  is_boss: boolean;
  zone: string;
  hp: number;
  danger_badges?: string[];
}

export interface ElementCell {
  element: string;
  resistance: number;
  tier: 'weak' | 'neutral' | 'resist' | 'heavy';
  profile_match: boolean;
}

export interface AchievementReminder {
  name: string;
  tip: string;
}

export interface MonsterCard {
  monster: Monster;
  count: number;
  elements: ElementCell[];
  best_profile_element?: string;
  best_profile_resistance?: number;
  danger_badges: string[];
  de_invuln_trigger?: string;
  dungeon_achievements?: AchievementReminder[];
  personal_note?: string;
  note_updated_at?: string;
}

export interface GroupElementSummary {
  element: string;
  avg_resistance: number;
  min_resistance: number;
  max_resistance: number;
  tier: 'weak' | 'neutral' | 'resist' | 'heavy';
  profile_match: boolean;
}

export interface FightCard {
  profile_name: string;
  profile_class: string;
  profile_level: number;
  profile_elements: string[];
  monsters: MonsterCard[];
  group_matrix: GroupElementSummary[];
  recommended_element?: string;
  all_danger_badges: string[];
}

export interface FightScanResult {
  view_type: string;
  card: FightCard;
  unmatched?: string[];
  model?: string;
  provider?: string;
  duration_ms?: number;
  keep_alive?: string;
}

export interface TacticsResponse {
  answer: string;
  model: string;
  provider: string;
  latency_ms: number;
}

export const api = {
  preflight: () => call<PreflightReport>('Preflight'),
  installEmulator: () => call<string>('InstallEmulator'),
  openAndroidStudioDownload: () => call<void>('OpenAndroidStudioDownload'),
  emuStatus: () => call<EmuStatus>('EmuStatus'),
  startEmu: (snap: boolean) => call<void>('StartEmu', snap),
  stopEmu: () => call<void>('StopEmu'),
  openStore: () => call<void>('OpenStore'),
  playGame: () => call<void>('PlayGame'),
  takeScreenshot: () => call<string>('TakeScreenshot'),
  takeScreenshotTagged: (tag: string) => call<string>('TakeScreenshotTagged', tag),
  snapWindows: () => call<boolean>('SnapWindows'),
  confirmQuit: (stopEmu: boolean) => call<void>('ConfirmQuit', stopEmu),

  listProfiles: () => call<Profile[]>('ListProfiles'),
  activeProfile: () => call<Profile>('ActiveProfile'),
  switchProfile: (id: number) => call<Profile>('SwitchProfile', id),
  saveProfile: (p: Profile) => call<Profile>('SaveProfile', p),
  deleteProfile: (id: number) => call<void>('DeleteProfile', id),
  getSettings: () => call<AppSettings>('GetSettings'),
  saveSettings: (s: AppSettings) => call<void>('SaveSettings', s),
  setAlwaysOnTop: (on: boolean) => call<void>('SetAlwaysOnTop', on),

  listPrices: () => call<PriceEntry[]>('ListPrices'),
  setPrice: (item: string, unit: number, x10: number, x100: number) => call<unknown>('SetPrice', item, unit, x10, x100),
  analyzeCrafts: () => call<CraftAnalysis[]>('AnalyzeCrafts'),
  analyzeCraftsFiltered: (qty: number, onlyProfessions: boolean, withinBudget: boolean) =>
    call<CraftAnalysis[]>('AnalyzeCraftsFiltered', qty, onlyProfessions, withinBudget),
  priceCheckChecklist: () => call<PriceCheckItem[]>('PriceCheckChecklist'),
  listItems: (query: string) => call<GameItem[]>('ListItems', query),

  visionHealth: () => call<VisionHealth>('VisionHealth'),
  prewarmVision: () => call<void>('PrewarmVision'),
  captureHDVNow: () => call<HDVJob>('CaptureHDVNow'),
  enqueueHDVScreenshot: (filename: string) => call<HDVJob>('EnqueueHDVScreenshot', filename),
  getHDVQueue: () => call<HDVQueueSnapshot>('GetHDVQueue'),
  updateHDVStagedRow: (row: StagedRow) => call<void>('UpdateHDVStagedRow', row),
  commitHDVQueue: () => call<CommitSummary>('CommitHDVQueue'),
  clearHDVQueue: () => call<void>('ClearHDVQueue'),
  rankFarmSpots: () => call<FarmSpotRank[]>('RankFarmSpots'),
  logFarmSession: (
    zoneId: string,
    zoneName: string,
    durationSec: number,
    fightsDone: number,
    kamas: number,
    xp: number,
    notes: string,
  ) => call<FarmSession>('LogFarmSession', zoneId, zoneName, durationSec, fightsDone, kamas, xp, notes),
  listFarmSessions: () => call<FarmSession[]>('ListFarmSessions'),

  listBosses: () => call<Monster[]>('ListBosses'),
  listBossNotes: () => call<BossNote[]>('ListBossNotes'),
  saveBossNote: (n: BossNote) => call<BossNote>('SaveBossNote', n),
  searchFightMonsters: (query: string, bossesOnly: boolean) =>
    call<FightSearchResult[]>('SearchFightMonsters', query, bossesOnly),
  buildFightCard: (monsterIDs: number[]) => call<FightCard>('BuildFightCard', monsterIDs),
  scanFightScreenshot: (filename: string, dungeonMode: boolean) =>
    call<FightScanResult>('ScanFightScreenshot', filename, dungeonMode),
  getDungeonMode: () => call<boolean>('GetDungeonMode'),
  setDungeonMode: (enabled: boolean) => call<boolean>('SetDungeonMode', enabled),
  askFightTactics: (monsterIDs: number[], question: string) =>
    call<TacticsResponse>('AskFightTactics', monsterIDs, question),

  listCaptures: () => call<CaptureItem[]>('ListCaptures'),
  copyCaptureToClipboard: (filename: string) => call<void>('CopyCaptureToClipboard', filename),
  deleteCapture: (filename: string) => call<void>('DeleteCapture', filename),
  setCapturePinned: (filename: string, pinned: boolean) =>
    call<void>('SetCapturePinned', filename, pinned),
  pruneCaptures: () => call<string[]>('PruneCaptures'),

  getPlan: () => call<PlanView>('GetPlan'),
  toggleMilestoneTask: (milestoneID: string, taskID: string, completed: boolean) =>
    call<void>('ToggleMilestoneTask', milestoneID, taskID, completed),
  getSessionBrief: (goalMode: GoalMode, sessionMin: number) =>
    call<SessionBrief>('GetSessionBrief', goalMode, sessionMin),
  toggleCuratedMilestone: (track: TrackID, milestoneID: string, completed: boolean) =>
    call<void>('ToggleCuratedMilestone', track, milestoneID, completed),
  getCoachSnapshot: (goalMode: GoalMode, sessionMin: number) =>
    call<CoachSnapshot>('GetCoachSnapshot', goalMode, sessionMin),
  askCoach: (question: string, goalMode: GoalMode, sessionMin: number) =>
    call<CoachResponse>('AskCoach', question, goalMode, sessionMin),

  listGoalBuilds: () => call<GoalBuild[]>('ListGoalBuilds'),
  saveGoalBuild: (gb: GoalBuild) => call<GoalBuild>('SaveGoalBuild', gb),
  deleteGoalBuild: (id: number) => call<void>('DeleteGoalBuild', id),
  listBuildTemplates: () => call<BuildTemplate[]>('ListBuildTemplates'),
  applyBuildTemplate: (templateIDOrLevel: string, pin: boolean) =>
    call<BuildShoppingList>('ApplyBuildTemplate', templateIDOrLevel, pin),
  listClassGuides: () => call<ClassGuide[]>('ListClassGuides'),
  getClassRoadmap: (className: string, variationID: string, currentLevel: number) =>
    call<ClassRoadmap>('GetClassRoadmap', className, variationID, currentLevel),
  applyClassStageBuild: (classID: string, variationID: string, targetLevel: number, pin: boolean) =>
    call<BuildShoppingList>('ApplyClassStageBuild', classID, variationID, targetLevel, pin),
  importBuildText: (name: string, targetLevel: number, rawText: string, pin: boolean) =>
    call<BuildShoppingList>('ImportBuildText', name, targetLevel, rawText, pin),
  importBuildFromScreenshot: (filename: string, name: string, targetLevel: number, pin: boolean) =>
    call<BuildShoppingList>('ImportBuildFromScreenshot', filename, name, targetLevel, pin),
  priceGoalBuild: (id: number) => call<BuildShoppingList>('PriceGoalBuild', id),
  pinGoalBuild: (id: number) => call<BuildShoppingList>('PinGoalBuild', id),
  toggleBuildSlotOwned: (buildID: number, slot: string, owned: boolean) =>
    call<BuildShoppingList>('ToggleBuildSlotOwned', buildID, slot, owned),
  setBuildSlotMode: (buildID: number, slot: string, mode: string) =>
    call<BuildShoppingList>('SetBuildSlotMode', buildID, slot, mode),
  feedBuildMissingToWatchlist: (buildID: number) =>
    call<string[]>('FeedBuildMissingToWatchlist', buildID),
  findBuildUpgrades: (buildID: number, slot: string, maxBudget: number, includeUnsafe: boolean) =>
    call<UpgradeReport>('FindBuildUpgrades', buildID, slot, maxBudget, includeUnsafe),
  applyBuildUpgrade: (buildID: number, slot: string, itemName: string) =>
    call<BuildShoppingList>('ApplyBuildUpgrade', buildID, slot, itemName),
};
