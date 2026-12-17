use std::borrow::Cow;

use arboard::{Clipboard, ImageData};

/// Decodes PNG bytes and copies the image to the Windows clipboard.
pub fn copy_png_to_clipboard(png_bytes: &[u8]) -> Result<(), String> {
    let img = image::load_from_memory(png_bytes)
        .map_err(|e| format!("decode PNG for clipboard: {e}"))?;
    let rgba = img.to_rgba8();
    let (width, height) = rgba.dimensions();
    let mut clipboard = Clipboard::new().map_err(|e| format!("open clipboard: {e}"))?;
    clipboard
        .set_image(ImageData {
            width: width as usize,
            height: height as usize,
            bytes: Cow::Owned(rgba.into_raw()),
        })
        .map_err(|e| format!("set clipboard image: {e}"))
}
