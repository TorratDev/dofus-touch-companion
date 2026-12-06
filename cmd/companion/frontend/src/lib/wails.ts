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

export interface AppSettings {
  active_profile_id: number;
  hdv_crop_box: { x: number; y: number; width: number; height: number };
  hotkeys: { fight_screenshot: string; market_screenshot: string };
  ollama: { endpoint: string; model: string; vision_model: string; enabled: boolean };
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
}

export interface CraftAnalysis {
  result_id: number;
  result_name: string;
  profession: string;
  level: number;
  ingredient_cost: number;
  sell_price: number;
  listing_fee: number;
  net_profit: number;
  roi_percent: number;
  missing_prices: number;
  stale_prices: number;
}

export interface FarmSpotRank {
  zone_id: string;
  zone_name: string;
  level_range: string;
  kamas_per_hr: number;
  xp_per_hr: number;
  key_drops: string[];
  recommended: string;
  in_bracket: boolean;
}

export interface FarmSession {
  id: number;
  profile_id: number;
  zone_id: string;
  zone_name: string;
  duration_min: number;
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

export interface GoalBuild {
  id: number;
  profile_id: number;
  name: string;
  target_level: number;
  slots: Record<string, string>;
  notes: string;
  created_at: string;
  updated_at: string;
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

export const api = {
  preflight: () => call<PreflightReport>('Preflight'),
  emuStatus: () => call<EmuStatus>('EmuStatus'),
  startEmu: (snap: boolean) => call<void>('StartEmu', snap),
  stopEmu: () => call<void>('StopEmu'),
  openStore: () => call<void>('OpenStore'),
  playGame: () => call<void>('PlayGame'),
  takeScreenshot: () => call<string>('TakeScreenshot'),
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
  rankFarmSpots: () => call<FarmSpotRank[]>('RankFarmSpots'),
  logFarmSession: (zone: string, mins: number, kamas: number, xp: number, notes: string) =>
    call<FarmSession>('LogFarmSession', zone, mins, kamas, xp, notes),
  listFarmSessions: () => call<FarmSession[]>('ListFarmSessions'),

  listBosses: () => call<Monster[]>('ListBosses'),
  listBossNotes: () => call<BossNote[]>('ListBossNotes'),
  saveBossNote: (n: BossNote) => call<BossNote>('SaveBossNote', n),

  getPlan: () => call<PlanView>('GetPlan'),
  toggleMilestoneTask: (milestoneID: string, taskID: string, completed: boolean) =>
    call<void>('ToggleMilestoneTask', milestoneID, taskID, completed),

  listGoalBuilds: () => call<GoalBuild[]>('ListGoalBuilds'),
  saveGoalBuild: (gb: GoalBuild) => call<GoalBuild>('SaveGoalBuild', gb),
  deleteGoalBuild: (id: number) => call<void>('DeleteGoalBuild', id),
};
