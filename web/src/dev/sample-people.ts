import type { Ranked } from '../lib/api'

const HOUR = 3600
type Sample = Partial<Ranked> & Pick<Ranked, 'username'>

const ranked = (people: Sample[], top: number): Ranked[] =>
  people.map((p, i) => ({
    public: true,
    total_seconds: Math.round((top * HOUR) / (1 + i * 0.35)),
    active_days: Math.max(1, 6 - Math.floor(i / 2)),
    languages: [],
    ...p,
    rank: i + 1,
  }))

export const demoPeople = ranked(
  [
    { username: 'amina', display_name: 'Amina O.', country: 'KE', languages: ['Go', 'TypeScript'], role: 'owner' },
    { username: 'kamau', display_name: 'Kamau', country: 'KE', languages: ['Go', 'SQL'], you: true },
    { username: 'njeri', country: 'KE', languages: ['Python'], hireable: true },
    { username: 'otieno', display_name: 'Otieno', country: 'KE', languages: ['Rust', 'Go'] },
  ],
  39,
)

/** The server's limits: 40 characters for a name, 3 to 32 for a username, 40
 * for a language and 4 of them for one person. A week has 168 hours. */
export const worstPeople = ranked(
  [
    {
      username: 'christopher-alexander-montgomery',
      display_name: 'Christopher Alexander Montgomery III Esq',
      country: 'GS',
      languages: ['Protocol Buffer Text Format', 'Jupyter Notebook', 'Objective-C++', 'Visual Basic .NET'],
      hireable: true,
      role: 'owner',
      you: true,
      total_seconds: 167 * HOUR + 59 * 60,
      active_days: 7,
    },
    { username: 'joe', display_name: 'J', total_seconds: 101 * HOUR, active_days: 1 },
    {
      username: 'bartholomew_fitzgerald_northwind',
      country: 'VC',
      languages: ['TypeScript'],
      avatar: 404, // a picture that no longer loads
      hireable: true,
    },
    {
      username: 'noor-alhuda',
      display_name: 'نور الهدى عبد الرحمن',
      country: 'AE',
      languages: ['Vue', 'CSS', 'HTML', 'JSON'],
      avatar: 404,
      hireable: true,
      role: 'owner',
    },
    { username: 'wang-xiuying', display_name: '王秀英', country: 'CN', languages: ['Java', 'Kotlin', 'XML', 'Groovy'] },
    {
      username: 'priya',
      display_name: '👩🏽‍💻🚀🔥✨ Priya 🦊🌈🎉💯🙌',
      country: 'IN',
      languages: ['Python'],
      public: false,
    },
    { username: 'dang-han', display_name: 'Đặng Thị Ngọc Hân', country: 'VN', languages: ['PHP', 'Blade'] },
    {
      username: 'pipeline',
      display_name: 'Benachrichtigungseinstellungsverwaltung1',
      country: 'DE',
      languages: ['company-internal-pipeline-definition-lan'], // cut by the server
    },
    { username: 'markup', display_name: '<b>Sam</b> &amp; **Lee**', languages: ['C#', 'F#', 'C++', 'C'] },
    { username: 'just-started', languages: ['Text'], total_seconds: 30, active_days: 1 },
    { username: 'nothing-yet', display_name: 'nothing-yet', total_seconds: 0, active_days: 0 },
  ],
  90,
)

/** So many people, by repeating the awkward ones. */
export const manyPeople = (n: number): Ranked[] =>
  Array.from({ length: n }, (_, i) => ({
    ...worstPeople[i % worstPeople.length],
    username: `${worstPeople[i % worstPeople.length].username.slice(0, 27)}-${i + 1}`,
    rank: i + 1,
    you: i === 0,
    role: i === 0 ? 'owner' : 'member',
    total_seconds: Math.max(0, 167 * HOUR - i * 599),
  }))
