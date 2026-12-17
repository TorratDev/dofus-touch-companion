use crate::Result;
use crate::store::{AppSettings, Profile, Store};

#[derive(Clone)]
pub struct ProfileService {
    store: Store,
}

impl ProfileService {
    pub fn new(store: Store) -> Self {
        Self { store }
    }

    pub fn list_profiles(&self) -> Result<Vec<Profile>> {
        self.store.list_profiles()
    }

    /// Returns the active profile, creating a default one if the DB is empty.
    pub fn active_profile(&self) -> Result<Profile> {
        if let Some(p) = self.store.active_profile()? {
            return Ok(p);
        }
        self.store.save_profile(Profile::default())
    }

    pub fn save_profile(&self, p: Profile) -> Result<Profile> {
        self.store.save_profile(p)
    }

    pub fn switch_profile(&self, id: i64) -> Result<Profile> {
        self.store.switch_profile(id)
    }

    pub fn delete_profile(&self, id: i64) -> Result<()> {
        self.store.delete_profile(id)
    }

    pub fn settings(&self) -> Result<AppSettings> {
        self.store.get_settings()
    }

    pub fn save_settings(&self, cfg: &AppSettings) -> Result<()> {
        self.store.save_settings(cfg)
    }
}
