# Third-Party Licenses & Data Notices

`hf-pulse` is licensed under the Apache License, Version 2.0 (see [LICENSE](LICENSE)).
This project bundles or references the following third-party open-source software and public-domain datasets.

---

## Bundled Frontend Assets (`internal/web/static/`)

### 1. Leaflet (v1.9.4)
- **Files:** `internal/web/static/vendor/leaflet/leaflet.min.js`, `internal/web/static/vendor/leaflet/leaflet.min.css`
- **License:** BSD-2-Clause License
- **Copyright:** Copyright (c) 2010-2023, Vladimir Agafonkin; Copyright (c) 2010-2011, CloudMade
- **Homepage:** https://leafletjs.com/

```text
BSD 2-Clause License

Redistribution and use in source and binary forms, with or without modification,
are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this
   list of conditions and the following disclaimer.
2. Redistributions in binary form must reproduce the above copyright notice,
   this list of conditions and the following disclaimer in the documentation
   and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED.
```

### 2. htmx
- **Files:** `internal/web/static/js/htmx.min.js`
- **License:** Zero-Clause BSD (0BSD) / BSD-2-Clause License
- **Copyright:** Copyright (c) 2020-2024, Big Sky Software
- **Homepage:** https://htmx.org/

### 3. Natural Earth 110m Cultural Vectors (`world_110m.geojson`)
- **Files:** `internal/web/static/data/world_110m.geojson`
- **License:** Public Domain (CC0 / No Rights Reserved)
- **Source:** Natural Earth (`ne_110m_admin_0_countries.geojson`) — https://www.naturalearthdata.com/about/terms-of-use/
- **Notice:** Made with Natural Earth. Free vector and raster map data @ naturalearthdata.com.

---

## Optional External Map Tiles & Data Sources

- **External Map Tiles (`HF_PULSE_TILE_URL`):** Disabled by default. By default, `hf-pulse` renders only the bundled Public Domain Natural Earth vector basemap with zero external tile server requests. Operators who enable `HF_PULSE_TILE_URL` are responsible for complying with their chosen tile provider's Terms of Service and attribution requirements (`HF_PULSE_TILE_ATTRIBUTION`).
- **NOAA SWPC:** Public Domain (U.S. Government work).
- **PSKReporter:** Redistribution is disabled by default (`HF_PULSE_PSK_REDISTRIBUTABLE=false`).
- **WebSDR:** Opt-in and disabled by default (`HF_PULSE_WEBSDR_ENABLED=false`); only external reference links are displayed without proxying receiver audio.
