// Client reviews shown as cards in the "Reviews" section, in this order.
// The full list is on Flatica: https://flatica.ru/pro/olga-matrenina#reviews
//
// Each review:
//   author  – the client's name as it should appear on the site
//   rating  – stars, 1 to 5
//   date    – optional, shown under the name, e.g. "март 2025"
//   text    – { ru, en }; English is optional and falls back to Russian
//
// Example:
//   {
//     author: "Анна",
//     rating: 5,
//     date: "март 2025",
//     text: {
//       ru: "Текст отзыва.",
//       en: "Review text.",
//     },
//   },
//
// Publish a review only with its author's consent: the text belongs to them,
// and their name is personal data.
// With an empty list the section shows only the link to Flatica.
export const REVIEWS = [
  {
    author: "Алёна",
    rating: 5,
    date: "январь 2025",
    text: {
      ru: "После покупки квартиры, у нас не было сомнения, что оформление интерьера мы отдадим в руки профессионалу. Искали дизайнера в приложении HOUZZ достаточно долго и после того, как список понравившихся специалистов сократился до нескольких вариантов свой выбор мы остановили на Ольге Матрениной. Лаконичность и хороший вкус это то, что нас привлекло в ее работах. . После прочтения договора и первого взаимодействия сразу стало понятно, что Ольга очень системная, работа у нее четко отлажена по этапам и срокам. Мы понимали сколько вариантов нам предложат и сколько правок мы можем вносить.",
      en: "After buying our flat, we had no doubt that we would entrust the interior design to a professional. We searched for a designer on the HOUZZ app for quite some time, and once the list of specialists we liked had been narrowed down to a few options, we settled on Olga Matrenina. The simplicity and good taste in her work were what drew us to her. After reading the contract and our first interaction, it immediately became clear that Olga is very methodical; her work is clearly organised into stages and deadlines. We understood how many options we would be offered and how many changes we could make.",
    },
  },
  {
    author: "Татьяна Морозова",
    rating: 5,
    date: "декабрь 2023",
    text: {
      ru: "Страничку Ольги я увидела совершенно случайно в соцсети, а муж заметил работы Ольги на сайте houzz. При выборе больше всего меня привлекло то, что работы Ольги все разные и при этом все интересные, совершенно разные стили, решения и цвета. Ведь, и мы все разные и мне стало понятно, что человек не навязывает своё видение, а хорошо изучает клиента и его желания. Наш выбор был определён и сотрудничество сложилось замечательно.",
      en: "I came across Olga’s page quite by chance on social media, whilst my husband spotted her work on the Houzz website. What appealed to me most when making my choice was that Olga’s projects are all different yet equally interesting, featuring completely distinct styles, design solutions and colours. After all, we’re all different, and I realised that she doesn’t impose her own vision, but takes the time to really get to know the client and understand their wishes. Our choice was clear, and our collaboration went wonderfully.",
    },
  },
  {
    author: "Дмитрий",
    rating: 5,
    date: "март 2023",
    text: {
      ru: "с Ольгой было очень интересно и легко, каждый день с детской радостью мы ждали варианты решений по нашему пространству и на мой взгляд, все получилось идеально Ольга учла абсолютно все наши пожелания, особенности, капризы, заскоки итд, а ещё всегда была на связи. Ольга всегда была доброжелательна, профессиональна...",
      en: "Working with Olga was really interesting and easy; every day, with childlike excitement, we looked forward to seeing the design proposals for our space, and in my view, everything turned out perfectly. Olga took absolutely all our wishes, preferences, whims, sudden changes of mind and so on into account, and was always available. Olga was always friendly and professional...",
    },
  },
];
