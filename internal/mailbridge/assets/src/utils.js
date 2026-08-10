'use strict';

function clampNumber(value, { min, max, defaultValue }) {
  const parsed = Number.parseInt(value, 10);
  if (!Number.isFinite(parsed)) {
    return defaultValue;
  }

  return Math.min(Math.max(parsed, min), max);
}

function normalizeBoolean(value, defaultValue = false) {
  if (typeof value === 'boolean') {
    return value;
  }

  if (typeof value === 'string') {
    if (value.toLowerCase() === 'true') {
      return true;
    }
    if (value.toLowerCase() === 'false') {
      return false;
    }
  }

  return defaultValue;
}

function parseOptionalDate(value) {
  if (!value) {
    return null;
  }

  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return null;
  }

  return date;
}

function toAddressList(addressField) {
  if (!addressField || !Array.isArray(addressField.value)) {
    return [];
  }

  return addressField.value
    .map((item) => ({
      name: item.name || '',
      address: item.address || ''
    }))
    .filter((item) => item.address || item.name);
}

function makePreview(text, maxLength = 300) {
  if (!text) {
    return '';
  }

  const normalized = String(text).replace(/\s+/g, ' ').trim();
  if (normalized.length <= maxLength) {
    return normalized;
  }

  return `${normalized.slice(0, maxLength)}...`;
}

function serializeError(error) {
  return {
    name: error?.name || 'Error',
    message: error?.message || String(error),
    code: error?.code || null
  };
}

module.exports = {
  clampNumber,
  makePreview,
  normalizeBoolean,
  parseOptionalDate,
  serializeError,
  toAddressList
};
