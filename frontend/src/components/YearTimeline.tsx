import { useEffect, useState, type CSSProperties } from 'react'

import "./YearTimeline.css";
import type { MetroSchema, Station } from "../types/metro";

export type MetroCitySlug = string;

export type TimelineMark = {
  year: number;
  label: string;
};

export const CITY_YEAR_RANGES: Record<
  string,
  { label: string; start: number; end: number }
> = {
  "moscow": {
    label: "Москва",
    start: 1935,
    end: 2026,
  },
  "saint-petersburg": {
    label: "Санкт-Петербург",
    start: 1955,
    end: 2026,
  },
  "krasnoyarsk": {
    label: "Красноярск",
    start: 1983,
    end: 2026,
  },
};

export const CITY_YEAR_MARKS: Record<
  string,
  TimelineMark[]
> = {
  "moscow": [
    { year: 1935, label: "Открытие метро" },
  ],
  "saint-petersburg": [
    { year: 1955, label: "Открытие метро" },
    { year: 1961, label: "Открыта 2-я линия" },
    { year: 1967, label: "Открыта 3-я линия" },
    { year: 1978, label: "Открыто «Девяткино»" },
    { year: 1985, label: "Открыта 4-я линия" },
    { year: 1997, label: "Открыта 5-я линия" },
    { year: 2008, label: "Продление на юг" },
    { year: 2018, label: "Продление на запад" },
  ],
  "krasnoyarsk": [
    { year: 1983, label: "Принято постановление о строительстве" },
  ],
};

export function getCityTimeline(schema: MetroSchema) {
  const city = schema.city.slug;
  const knownRange = Object.prototype.hasOwnProperty.call(CITY_YEAR_RANGES, city)
    ? CITY_YEAR_RANGES[city as MetroCitySlug]
    : undefined;
  const years = schema.stations.flatMap((station) =>
    typeof station.year === "number" && Number.isFinite(station.year) && station.year > 0
      ? [station.year]
      : [],
  );
  const currentYear = new Date().getFullYear();
  const start = years.length > 0 ? Math.min(...years) : 1900;
  const end = years.length > 0
    ? Math.max(currentYear, ...years)
    : currentYear;

  return {
    range: knownRange
      ? { ...knownRange, end: Math.max(knownRange.end, currentYear) }
      : { label: schema.city.name, start, end },
    currentYear,
    marks: knownRange
      ? CITY_YEAR_MARKS[city as MetroCitySlug]
      : years.length > 0
        ? [{ year: start, label: "Первые найденные даты станций" }]
        : [{ year: start, label: "Исторический диапазон схемы" }],
    hasYears: true,
  };
}

export function isStationVisibleInYear(
  station: Pick<Station, "year">,
  selectedYear: number,
  currentYear: number,
) {
  return (station.year ?? currentYear) <= selectedYear;
}

type Props = {
  timeline: ReturnType<typeof getCityTimeline>;
  year: number;
  enabled: boolean;
  onYearChange: (year: number) => void;
  knownYears: number;
};

export default function YearTimeline({ timeline, year, enabled, onYearChange, knownYears }: Props) {
  const { range } = timeline;
  const [playing, setPlaying] = useState(false);
  const selectedYear = Math.max(range.start, Math.min(range.end, year));
  const canPlay = enabled && knownYears > 0 && range.end > range.start;

  useEffect(() => {
    if (!playing || !canPlay) return;
    if (selectedYear >= range.end) return;
    const timer = window.setTimeout(() => onYearChange(selectedYear + 1), 650);
    return () => window.clearTimeout(timer);
  }, [playing, canPlay, selectedYear, range.end, onYearChange]);

  const progress = ((selectedYear - range.start) / (range.end - range.start || 1)) * 100;
  const step = range.end - range.start > 40 ? 20 : 10;
  const ticks = [range.start];
  for (let tick = Math.ceil((range.start + 1) / step) * step; tick < range.end; tick += step) {
    if (tick - range.start > step * 0.4 && range.end - tick > step * 0.4) ticks.push(tick);
  }
  if (range.end !== range.start) ticks.push(range.end);
  const isPlaying = playing && canPlay && selectedYear < range.end;

  return (
    <section className={`year-timeline ${enabled ? 'is-enabled' : ''}`} aria-label="История метро">
      <div className="year-timeline__controls">
        {enabled && <>
          <button type="button" className="year-timeline__play" disabled={!canPlay}
            aria-label={isPlaying ? 'Приостановить историю' : 'Воспроизвести историю'}
            onClick={() => {
              if (selectedYear >= range.end) { onYearChange(range.start); setPlaying(true); }
              else setPlaying(!playing);
            }}>
            {isPlaying ? 'Ⅱ' : '▶'}
          </button>
          <output className="year-timeline__selected" aria-label="Выбранный год">{selectedYear}</output>
        </>}
      </div>
      {enabled ? <div className="year-timeline__body">
        <div className="year-timeline__scale">
          <input className="year-timeline__range" type="range" min={range.start} max={range.end} step={1}
            value={selectedYear} disabled={knownYears === 0 || range.start === range.end}
            style={{ '--timeline-progress': `${progress}%` } as CSSProperties}
            aria-label={`Год на карте: ${range.label}`} aria-valuetext={`${selectedYear} год`}
            onChange={(event) => { setPlaying(false); onYearChange(Number(event.target.value)); }} />
          <div className="year-timeline__ticks">
            {ticks.map((tick, index) => <button key={tick} type="button" tabIndex={-1}
              className={index === 0 ? 'is-first' : index === ticks.length - 1 ? 'is-last' : ''}
              style={{ left: `${((tick - range.start) / (range.end - range.start || 1)) * 100}%` }}
              disabled={knownYears === 0}
              onClick={() => { setPlaying(false); onYearChange(tick); }}>{tick}</button>)}
          </div>
        </div>
      </div> : <p className="year-timeline__hint">Актуальная сеть · включите, чтобы выбрать год</p>}
    </section>
  );
}
