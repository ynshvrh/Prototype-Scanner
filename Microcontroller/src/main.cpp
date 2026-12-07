#include <Arduino.h>
#include <WiFi.h>
#include <HTTPClient.h>
#include <ArduinoJson.h>
#include <Wire.h>
#include <U8g2lib.h>

constexpr int BTN_PIN = 4;
constexpr char WIFI_SSID[] = "Wokwi-GUEST";
constexpr char WIFI_PASS[] = "";
constexpr size_t MAX_SERIAL_LEN = 128;
// Allow time for Pinggy tunnel and local backend response.
constexpr uint16_t HTTP_TIMEOUT_MS = 15000;

#ifndef SCAN_URL
#define SCAN_URL ""
#endif

#ifndef TEST_BARCODE
#define TEST_BARCODE "3017620422003"
#endif

U8G2_SSD1306_128X64_NONAME_F_HW_I2C oled(U8G2_R0, U8X8_PIN_NONE);
String serialBuffer;

void drawStatus(const char* line1, const char* line2) {
  // Update both text lines on the OLED display.
  oled.clearBuffer();
  oled.setFont(u8g2_font_ncenB08_tr);
  oled.drawStr(0, 18, line1);
  oled.setFont(u8g2_font_6x12_tr);
  oled.drawStr(0, 40, line2);
  oled.sendBuffer();
}

void sendScan(const char* barcode) {
  if (WiFi.status() != WL_CONNECTED) {
    drawStatus("Wi-Fi error", "Reconnect...");
    Serial.println("Wi-Fi is not connected");
    return;
  }

  if (SCAN_URL[0] == '\0') {
    drawStatus("Config error", "SCAN_URL empty");
    Serial.println("SCAN_URL is not defined");
    return;
  }

  drawStatus("Scanning...", barcode);
  HTTPClient http;
  http.setTimeout(HTTP_TIMEOUT_MS);
  http.begin(SCAN_URL);
  http.addHeader("Content-Type", "application/json");

  String payload;
  JsonDocument reqDoc;
  reqDoc["barcode"] = barcode;
  serializeJson(reqDoc, payload);

  int code = http.POST(payload);
  String body = http.getString();
  http.end();

  if (code <= 0) {
    drawStatus("HTTP failed", HTTPClient::errorToString(code).c_str());
    Serial.printf("HTTP error: %s\n", HTTPClient::errorToString(code).c_str());
    return;
  }

  // Parse backend response and update status output.
  JsonDocument resDoc;
  DeserializationError err = deserializeJson(resDoc, body);
  bool ok = !err && (resDoc["ok"] | false);

  if (code == 200 && ok) {
    const char* name = resDoc["name"] | "Found";
    drawStatus("OK: Saved", name);
    Serial.printf("Found: %s\n", name);
  } else {
    const char* reason = !err ? (resDoc["error"] | "Not found") : "Bad JSON";
    drawStatus("Not found", reason);
    Serial.printf("Scan failed (%d): %s\n", code, reason);
  }
}

String normalizeBarcodeInput(String raw) {
  // Strip optional prefix and surrounding whitespace.
  raw.trim();
  if (raw.startsWith("SCAN:") || raw.startsWith("scan:")) {
    raw = raw.substring(5);
    raw.trim();
  } else if (raw.startsWith("CODE:") || raw.startsWith("code:")) {
    raw = raw.substring(5);
    raw.trim();
  }
  return raw;
}

void handleSerialInput() {
  // Read line-delimited barcode input from serial.
  while (Serial.available() > 0) {
    char c = static_cast<char>(Serial.read());
    if (c == '\r') {
      continue;
    }
    if (c == '\n') {
      String barcode = normalizeBarcodeInput(serialBuffer);
      serialBuffer = "";
      if (barcode.length() > 0) {
        Serial.printf("Serial scan: %s\n", barcode.c_str());
        sendScan(barcode.c_str());
      }
    } else if (serialBuffer.length() < MAX_SERIAL_LEN) {
      serialBuffer += c;
    } else {
      serialBuffer = "";
      Serial.println("Serial input too long, buffer cleared");
    }
  }
}

void setup() {
  Serial.begin(115200);
  pinMode(BTN_PIN, INPUT_PULLUP);
  oled.begin();
  drawStatus("Connecting Wi-Fi", WIFI_SSID);

  WiFi.begin(WIFI_SSID, WIFI_PASS);
  while (WiFi.status() != WL_CONNECTED) {
    delay(300);
  }
  drawStatus("Ready", "Type code or Scan");
  Serial.println("Ready: type barcode + Enter in Serial, or press Scan button.");
}

void loop() {
  handleSerialInput();

  // Detect falling edge with basic debounce on the scan button.
  static int lastState = HIGH;
  int reading = digitalRead(BTN_PIN);

  if (lastState == HIGH && reading == LOW) {
    delay(40);
    if (digitalRead(BTN_PIN) == LOW) {
      sendScan(TEST_BARCODE);
    }
  }
  lastState = reading;
  delay(10);
}