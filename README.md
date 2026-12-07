# Prototype-Scanner

Local end-to-end barcode scanning workflow connecting a simulated ESP32 (Wokwi) with an OLED display and a **Scan** button through a Pinggy tunnel to a local Go backend and PostgreSQL database.
 
## Architecture
 
| Component | Location | Responsibility |
|---|---|---|
| **ESP32 Firmware** | `Microcontroller/src/main.cpp` | Connects to Wi-Fi (`Wokwi-GUEST`), displays status on a 128x64 SSD1306 OLED screen via U8g2, and sends HTTP `POST` requests (`application/json`) to `/api/v1/scan` when the Scan button is pressed or when a line is sent via Serial. |
| **Build Flag Injection** | `Microcontroller/env_flags.py` | Reads `SCAN_URL` from the environment or falls back to the root `.env` file and passes it as a C++ build macro. |
| **Root Runner Script** | `start.py` | Starts the Docker Compose stack, opens a Pinggy SSH reverse tunnel to `localhost:<port>`, updates `SCAN_URL` in the root `.env` file, and builds the firmware with PlatformIO (`pio run`). |
| **Go Backend and PostgreSQL** | `Microservice/main.go` | Receives barcode JSON, looks up product details from OpenFoodFacts, upserts the product into PostgreSQL, and returns JSON with `ok`, `barcode`, `name`, or `error`. |
 
## Configuration
 
Keep a **single** `.env` file in the project root and do not keep a duplicate `.env` inside `Microcontroller`. Use `.env.example` as a template:
 
```env
PORT=8080
DB_HOST=localhost
DB_PORT=5432
DB_USER=app
DB_PASSWORD=app
DB_NAME=barcodes
SCAN_URL=
```
 
## Running Locally
 
1. Copy `.env.example` to `.env` in the project root and set your database and service variables:
 
```bash
cp .env.example .env
```
 
2. Run the root runner script (optionally passing a local port, default `8080`):
 
```bash
python3 start.py 8080
```
 
3. Start the Wokwi simulation in VS Code and wait until the OLED shows `Ready`.
4. Press the **Scan** button in Wokwi and verify the result on the OLED display, in the Wokwi Terminal, and in PostgreSQL.
 
## Notes
 
- Check logs in Wokwi Terminal during simulation; an external serial monitor is not required for button scans.
- `HTTP_TIMEOUT_MS` is set to `15000` ms in `main.cpp` to tolerate tunnel startup and network latency.
 